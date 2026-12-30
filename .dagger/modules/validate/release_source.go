// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/internal/dagger"
	"dagger/validate/release/tags"
)

const (
	// archiveStem starts the name of the archive of a release's source, archiveSuffix ends
	// it, and the version is between. bundleSuffix follows the name of the archive in that of
	// its signed provenance.
	archiveStem, archiveSuffix, bundleSuffix = "khres-", ".tar.gz", ".sigstore.json"
	// imageSuffix ends the name of each file of a release that holds an image's provenance.
	imageSuffix = ".intoto.jsonl"

	// provenanceType is what cosign calls SLSA provenance, and statementType the type of the
	// statement that GitHub signs of a release.
	provenanceType = "slsaprovenance1"
	statementType  = "https://in-toto.io/attestation/release/v0.2"

	// githubTrust serves the certificates that GitHub signs its statements by, as a TUF
	// repository, and trustRoot is the digest of the version of its root to start from, the
	// one that GitHub's CLI holds. Each later version is signed by the one before.
	githubTrust = "https://tuf-repo.github.com"
	trustStart  = "3.root.json"
	trustRoot   = "98cba97be9075bc98b2322de3de85fbd1b70ec7392991dfd2f53d215bede1a8d"
	// githubSigner is who signs GitHub's statements, as the certificate names it.
	githubSigner = "https://dotcom.releases.github.com"
)

// githubTrusting returns ctr, of cosign, trusting the certificates that GitHub signs its
// statements of releases by, which are not Sigstore's. They are read anew for each nonce.
func githubTrusting(ctr *dagger.Container, nonce string) *dagger.Container {
	return declaration.WithNonce(ctr, nonce).
		WithEnvVariable("TUF_ROOT", "/tmp/github").
		WithExec([]string{
			"initialize", "--mirror=" + githubTrust, "--root=" + githubTrust + "/" + trustStart,
			"--root-checksum=" + trustRoot,
		}, dagger.ContainerWithExecOpts{UseEntrypoint: true})
}

// stated reports whether GitHub signed a statement that version was released from commit. A
// statement that says so and doesn't verify is an error: GitHub's own API gave it.
func (r *releases) stated(ctx context.Context, version, commit string) (bool, error) {
	bundles, err := r.statements(ctx, commit)
	if err != nil {
		return false, err
	}

	for _, bundle := range bundles {
		statement, err := tags.ReadStatement(bundle)
		if err != nil {
			return false, fmt.Errorf("GitHub's statement of %s: %w", version, err)
		}

		if !statement.Releases(strings.TrimPrefix(r.source, github), version, commit) {
			continue
		}

		const at = "/statement.json"

		_, why, err := r.cosignSays(ctx, r.github.WithNewFile(at, bundle), append([]string{
			"verify-blob-attestation", "--bundle=" + at, "--type=" + statementType,
			"--digest=" + commit, "--digestAlg=sha1",
		}, r.githubSigner...))
		if err != nil {
			return false, err
		}

		if why != "" {
			return false, fmt.Errorf("verify GitHub's statement of %s: %w", version, errors.New(why))
		}

		return true, nil
	}

	return false, nil
}

// archive returns what the provenance of version's source says, given the files that the
// release carries, each one's digest by its name.
func (r *releases) archive(
	ctx context.Context, version string, files map[string]string,
) (*tags.Archive, error) {
	name := archiveStem + version + archiveSuffix

	digest, ok := files[name]
	if !ok {
		return &tags.Archive{Refused: tags.RuleNoArchive, Why: "the release has no " + name}, nil
	}

	bundleDigest, ok := files[name+bundleSuffix]
	if !ok {
		return &tags.Archive{
			Refused: tags.RuleNoProvenance, Why: "the release has no " + name + bundleSuffix,
		}, nil
	}

	source, signed := r.file(version, name, digest), r.file(version, name+bundleSuffix, bundleDigest)

	bundle, err := signed.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name+bundleSuffix, err)
	}

	statement, err := tags.ReadStatement(bundle)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name+bundleSuffix, err)
	}

	if !statement.Of(name, digest) {
		return &tags.Archive{Refused: tags.RuleOther, Why: fmt.Sprintf(
			"its provenance is of %s, not of %s %s", statement.Subjects(), name, digest)}, nil
	}

	refused, err := r.unsigned(ctx, name, source, signed)
	if refused != nil || err != nil {
		return refused, err
	}

	commit, err := statement.Commit(r.source)
	if err != nil {
		//nolint:nilerr // that it names no commit of the repository is what is found
		return &tags.Archive{Refused: tags.RuleSource, Why: err.Error()}, nil
	}

	return r.contents(ctx, version, commit, source)
}

// unsigned returns why the provenance in signed, of source, doesn't count, or nil when the
// release's workflow signed it.
func (r *releases) unsigned(
	ctx context.Context, name string, source, signed *dagger.File,
) (*tags.Archive, error) {
	const dir = "/source/"

	ctr := r.cosign.WithMountedFile(dir+name, source).WithMountedFile(dir+name+bundleSuffix, signed)
	says := func(flags []string) (string, error) {
		_, why, err := r.cosignSays(ctx, ctr, append([]string{
			"verify-blob-attestation", "--bundle=" + dir + name + bundleSuffix,
			"--type=" + provenanceType, dir + name,
		}, flags...))

		return why, err
	}

	why, err := says(r.archiver)
	if why == "" || err != nil {
		return nil, err
	}

	unverified, err := says(r.anyone)
	if err != nil {
		return nil, err
	}

	if unverified != "" {
		return nil, fmt.Errorf("verify the provenance of %s: %w", name, errors.New(unverified))
	}

	return &tags.Archive{
		Refused: tags.RuleSigner,
		Why:     "another than the release's workflow signed its provenance: " + why,
	}, nil
}

// contents returns an archive of commit, refused when the files in source, the archive of
// version, are not the commit's.
func (r *releases) contents(
	ctx context.Context, version, commit string, source *dagger.File,
) (*tags.Archive, error) {
	dir, err := os.MkdirTemp("", "source")
	if err != nil {
		return nil, fmt.Errorf("make a directory: %w", err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	at, err := source.Export(ctx, filepath.Join(dir, "archive"))
	if err != nil {
		return nil, fmt.Errorf("read the source of %s: %w", version, err)
	}

	opened, err := os.DirFS(filepath.Dir(at)).Open(filepath.Base(at))
	if err != nil {
		return nil, fmt.Errorf("read the source of %s: %w", version, err)
	}

	defer func() { _ = opened.Close() }()

	holds, err := tags.Tree(opened, archiveStem+version)
	if errors.Is(err, tags.ErrArchive) {
		return &tags.Archive{Refused: tags.RuleContent, Why: err.Error()}, nil
	}

	if err != nil {
		return nil, err
	}

	tree, err := r.tree(ctx, commit)
	if err != nil {
		return nil, err
	}

	if holds != tree {
		return &tags.Archive{Refused: tags.RuleContent, Why: fmt.Sprintf(
			"its files make the tree %s, and those of commit %s the tree %s", holds, commit, tree)}, nil
	}

	return &tags.Archive{Commit: commit}, nil
}

// fileOf returns the file called name that the release version of repository carries.
func fileOf(repository, version, name, digest string) *dagger.File {
	return core.HTTP(github+repository+"/releases/download/"+version+"/"+name,
		core.HTTPOpts{Checksum: digest})
}
