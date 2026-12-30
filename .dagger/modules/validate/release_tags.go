// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/semver"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/cosign"
	"dagger/validate/internal/dagger/clients/kustomize"
	"dagger/validate/internal/dagger/clients/release"
	vulnvalidate "dagger/validate/internal/dagger/clients/vuln-validate"
	"dagger/validate/release/tags"
)

const (
	// firstCompared is the first release whose images were all built from the commit its tag
	// names. Those of v0.1.0 were built from an earlier one. A release from firstArchived on
	// carries the signed archive of its source.
	firstCompared, firstArchived = "v0.2.0", "v0.4.1"

	// github is where the repository is, and imagesHost where its images are.
	github, imagesHost = "https://github.com/", "ghcr.io/"
	// imagePrefix starts the name of each image a release publishes.
	imagePrefix = "khres-"
	// publisher is the workflow that signs the provenance of a release's images, and archiver
	// of the archive of its source, as the certificate of each signature names it after the
	// repository. actionsIssuer is who vouches for that.
	publisher     = "/.github/workflows/publish.yaml@refs/heads/main"
	archiver      = "/.github/workflows/release.yaml@refs/heads/main"
	actionsIssuer = "https://token.actions.githubusercontent.com"
)

// ReleaseTags fails when the Git tag of a release names another commit than what is signed
// about the release does. It returns a Markdown table of the releases it compared.
//
// A release's tag is what a consumer pins, and nothing signs it. So this compares the commit
// that each release's tag names, from v0.2.0 on, with three statements that are signed:
//
//   - GitHub's own of each immutable release, which names its tag, its commit and its files.
//   - The provenance of the archive of its source, which a release carries from v0.4.1 on. It
//     must be signed by release.yaml on main, name the archive by the release's version, and
//     name the commit whose files the archive holds.
//   - The provenance of each of its images, for a release that published any, signed by
//     publish.yaml on main.
//
// It finds a tag that names another commit, a release whose tag is gone, a tag that no
// release has, and any of these that is missing, of something else or signed by anyone else.
// It finds an image, too, that a release says it published and the registry no longer has.
// What a release says it published is the subjects of the provenance files it carries.
//
// It looks for the images of the functions that the workspace has as well, which find a
// release that was deleted with its tag. One of these that the registry has no public image
// of, as one no release has published yet, is named under the table and left out. It could
// not run when the repository has no release to compare, when one is still being made, or
// when GitHub, the registry or Sigstore cannot be asked, or gives a statement that cannot be
// read.
//
// It is not a check, since what it reads changes with no change here.
// +cache="session"
func (*Validate) ReleaseTags(
	ctx context.Context,
	ws *dagger.Workspace,
	// The GitHub repository that makes the releases, as owner/name.
	repository string,
	// A GitHub token to read the releases with. Without one GitHub limits how often an
	// address may ask.
	// +optional
	token *dagger.Secret,
	// A value made for this one run, which its receipt repeats.
	// +optional
	nonce string,
) (string, error) {
	// GitHub, the registry and Sigstore are asked anew each run, and the same in one run.
	fresh := cmp.Or(nonce, time.Now().UTC().Format(time.RFC3339Nano))
	signedBy := func(workflow string) []string {
		return []string{
			"--certificate-identity=" + github + repository + workflow,
			"--certificate-oidc-issuer=" + actionsIssuer,
		}
	}

	return (&releases{
		remote: github + repository, source: github + repository,
		since: firstCompared, archived: firstArchived, nonce: nonce, now: time.Now(),
		made: func(ctx context.Context) (map[string]map[string]string, error) {
			return madeReleases(ctx, repository, token)
		},
		statements: func(ctx context.Context, commit string) ([]string, error) {
			return release.New().Statements(ctx, repository, commit,
				release.ReleaseStatementsOpts{Token: token})
		},
		file: func(version, name, digest string) *dagger.File {
			return fileOf(repository, version, name, digest)
		},
		tree: func(ctx context.Context, commit string) (string, error) {
			return tags.CommitTree(ctx, github+repository, commit)
		},
		built: func(ctx context.Context) ([]string, error) {
			return builtImages(ctx, declaration.Sources(ws), repository)
		},
		listed: func(ctx context.Context, tag string) ([]string, error) {
			return vulnvalidate.New().ReleasedImages(repository,
				vulnvalidate.VulnValidateReleasedImagesOpts{Tag: tag, Token: token}).Images(ctx)
		},
		cosign:    declaration.WithNonce(cosign.New().Ctr(), fresh),
		github:    githubTrusting(cosign.New().Ctr(), fresh),
		publisher: signedBy(publisher), archiver: signedBy(archiver),
		githubSigner: []string{
			"--certificate-identity=" + githubSigner,
			// GitHub's certificates name no issuer, and cosign wants to be told of one.
			"--certificate-oidc-issuer-regexp=.*",
			// GitHub signs with its own time stamps, and records nothing in Sigstore's logs.
			"--timestamp-threshold=1", "--rekor-threshold=0", "--insecure-ignore-sct",
		},
		anyone: []string{"--certificate-identity-regexp=.*", "--certificate-oidc-issuer-regexp=.*"},
	}).compare(ctx)
}

// madeReleases returns the files of each release that repository has published, by its
// version: the digest of each by its name.
func madeReleases(
	ctx context.Context, repository string, token *dagger.Secret,
) (map[string]map[string]string, error) {
	published, err := release.New().Published(ctx, repository,
		release.ReleasePublishedOpts{Token: token})
	if err != nil {
		return nil, err
	}

	made := make(map[string]map[string]string, len(published))

	for i := range published {
		version, err := published[i].Version(ctx)
		if err != nil {
			return nil, err
		}

		files, err := published[i].Files(ctx)
		if err != nil {
			return nil, err
		}

		made[version] = map[string]string{}

		for _, file := range files {
			name, digest, _ := strings.Cut(file, "@")
			made[version][name] = digest
		}
	}

	return made, nil
}

// builtImages returns the names, without a tag, of the images that a release of
// repository from source publishes: one for each KRM function, and none without any.
func builtImages(
	ctx context.Context, source *dagger.Directory, repository string,
) ([]string, error) {
	functions, err := kustomize.New().Functions(ctx, source)
	if err != nil {
		return nil, err
	}

	owner, _, _ := strings.Cut(repository, "/")
	images := make([]string, len(functions))

	for i := range functions {
		name, err := functions[i].ImageName(ctx, kustomize.KustomizeKrmFunctionImageNameOpts{
			Within: "github.com/" + repository + "/" + project.Root, Prefix: imagePrefix,
		})
		if err != nil {
			return nil, err
		}

		images[i] = imagesHost + owner + "/" + name
	}

	return images, nil
}

// errNoReleases is why nothing could be compared.
var errNoReleases = errors.New("it has neither a release nor a release's tag")

// errUnderway is why a release could not be judged yet.
var errUnderway = errors.New(
	"its images were signed within two hours, and its tag or the release is not there: " +
		"it may still be under way, and a later run tells")

// releases is where the releases of a repository are read from, and who signs them.
type releases struct {
	// remote is the address of the Git repository whose tags are compared, and source what
	// provenance calls it.
	remote, source string
	// made returns the files of each release, by its version, and statements what GitHub
	// signed about the releases made from commit, as Sigstore bundles.
	made       func(ctx context.Context) (map[string]map[string]string, error)
	statements func(ctx context.Context, commit string) ([]string, error)
	// file returns a file of the release version, and tree the name of the tree of commit.
	file func(version, name, digest string) *dagger.File
	tree func(ctx context.Context, commit string) (string, error)
	// built returns the images that the next release publishes, without a tag, and listed
	// those that the release at tag says it published, each by its digest.
	built  func(ctx context.Context) ([]string, error)
	listed func(ctx context.Context, tag string) ([]string, error)
	// since is the first release to compare, and archived the first with the archive of its
	// source.
	since, archived string
	// cosign is a container of cosign, with whatever file the flags name, and github one that
	// trusts who signs GitHub's statements.
	cosign, github *dagger.Container
	// publisher has cosign accept provenance of an image signed by who must sign it, archiver
	// that of the source, githubSigner GitHub's statements, and anyone what others signed too,
	// so that provenance somebody else signed is told from what cannot be verified.
	publisher, archiver, githubSigner, anyone []string
	nonce                                     string
	// now is when they are read.
	now time.Time
}

// compare is ReleaseTags of r.
func (r *releases) compare(ctx context.Context) (string, error) {
	table := ""

	err := keep(ctx, "validate release-tags", func(run *sarif.Run) error {
		outcome.Repeat(run, r.nonce)

		compared, unpublished, err := r.read(ctx)
		if err != nil {
			return err
		}

		for i := range compared {
			outcome.Reported(run, outcome.KindGitRefs, tags.Ref(compared[i].Version))
		}

		judge(run, tags.Compare(compared))

		table = releasesTable(compared, unpublished)

		return nil
	})

	return table, err
}

// read returns what is known of each release, from the oldest, and the names of the images
// built here that the registry has none of.
func (r *releases) read(ctx context.Context) (all []tags.Release, unpublished []string, err error) {
	commits, err := tags.Tagged(ctx, r.remote)
	if err != nil {
		return nil, nil, err
	}

	made, err := r.made(ctx)
	if err != nil {
		return nil, nil, err
	}

	published, err := r.published(ctx, made)
	if err != nil {
		return nil, nil, err
	}

	images, unpublished, err := r.inRegistry(ctx, published)
	if err != nil {
		return nil, nil, err
	}

	versions := slices.Concat(slices.Collect(maps.Keys(commits)), slices.Collect(maps.Keys(made)))
	for i := range images {
		versions = append(versions, images[i].Version)
	}

	versions = slices.Compact(tags.Released(versions, r.since))
	if len(versions) == 0 {
		return nil, nil, fmt.Errorf("%s: %w", r.remote, errNoReleases)
	}

	all = make([]tags.Release, len(versions))
	group, ctx := errgroup.WithContext(ctx)

	for i, version := range versions {
		files, isMade := made[version]
		all[i] = tags.Release{
			Version: version, Commit: commits[version], Made: isMade, Published: published[version],
			Images: slices.DeleteFunc(slices.Clone(images), func(image tags.Image) bool {
				return image.Version != version
			}),
		}

		if all[i].Underway(r.now) {
			return nil, nil, fmt.Errorf("%s: %w", version, errors.Join(errUnderway, group.Wait()))
		}

		if isMade {
			group.Go(func() error { return r.readSigned(ctx, &all[i], files) })
		}
	}

	return all, unpublished, group.Wait()
}

// readSigned fills one, a release that carries files, with what is signed about it.
func (r *releases) readSigned(
	ctx context.Context, one *tags.Release, files map[string]string,
) (err error) {
	if one.Commit != "" {
		if one.Stated, err = r.stated(ctx, one.Version, one.Commit); err != nil {
			return err
		}
	}

	if semver.Compare(one.Version, r.archived) >= 0 {
		one.Archive, err = r.archive(ctx, one.Version, files)
	}

	return err
}

// published returns the names, without a tag, of the images that each release of made says it
// published, by its version. A release with no provenance of an image published none.
func (r *releases) published(
	ctx context.Context, made map[string]map[string]string,
) (map[string][]string, error) {
	var versions []string

	for _, version := range tags.Released(slices.Collect(maps.Keys(made)), r.since) {
		if publishedImages(made[version]) {
			versions = append(versions, version)
		}
	}

	named := make([][]string, len(versions))
	group, ctx := errgroup.WithContext(ctx)

	for i, version := range versions {
		group.Go(func() error {
			images, err := r.listed(ctx, version)
			if err != nil {
				return fmt.Errorf("read what release %s published: %w", version, err)
			}

			for _, image := range images {
				name, _, _ := strings.Cut(image, "@")
				named[i] = append(named[i], name)
			}

			return nil
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	published := make(map[string][]string, len(versions))
	for i, version := range versions {
		published[version] = named[i]
	}

	return published, nil
}

// inRegistry returns each image of each release that the registry has, of those published by
// a release and those built here, and the names of the images built here that it has none of.
func (r *releases) inRegistry(
	ctx context.Context, published map[string][]string,
) (images []tags.Image, unpublished []string, err error) {
	names, err := r.built(ctx)
	if err != nil {
		return nil, nil, err
	}

	released := slices.Concat(slices.Collect(maps.Values(published))...)
	names = slices.Concat(names, released)
	slices.Sort(names)
	names = slices.Compact(names)

	versions, err := r.versions(ctx, names)
	if err != nil {
		return nil, nil, err
	}

	for _, name := range names {
		// One that a release published is a finding, so it is not named here too.
		if _, ok := versions[name]; !ok && !slices.Contains(released, name) {
			unpublished = append(unpublished, name)
		}

		for _, version := range versions[name] {
			images = append(images, tags.Image{Name: name, Version: version})
		}
	}

	group, ctx := errgroup.WithContext(ctx)

	for i := range images {
		group.Go(func() error { return r.readProvenance(ctx, &images[i]) })
	}

	return images, unpublished, group.Wait()
}

// versions returns the releases that the registry has of each of names, without those that
// it has no public image of. It fails when the registry won't say.
func (r *releases) versions(ctx context.Context, names []string) (map[string][]string, error) {
	var (
		found    = map[string][]string{}
		readable string
		refused  []error
		unknown  []string
	)

	for _, name := range names {
		versions, err := tags.Versions(ctx, name, r.since)

		switch {
		case err == nil:
			found[name], readable = versions, name
		case errors.Is(err, tags.ErrRefused):
			unknown, refused = append(unknown, name), append(refused, err)
		case !errors.Is(err, tags.ErrUnpublished):
			return nil, err
		}
	}

	if readable == "" {
		return found, errors.Join(refused...)
	}

	for _, name := range unknown {
		absent, err := tags.Absent(ctx, name, readable)
		if err != nil {
			return nil, err
		}

		if !absent {
			return nil, fmt.Errorf("%s: %w", name, tags.ErrRefused)
		}
	}

	return found, nil
}

// readProvenance fills image with the commits its provenance names, or with why it has none
// that counts.
func (r *releases) readProvenance(ctx context.Context, image *tags.Image) error {
	ref, attested, err := image.Attested(ctx)
	if err != nil {
		return err
	}

	if !attested {
		image.Refused, image.Why = tags.RuleNoProvenance, "nobody signed provenance of it"

		return nil
	}

	envelopes, why, err := r.verified(ctx, ref, r.publisher)
	if err != nil {
		return err
	}

	if why != "" {
		_, unverified, askedErr := r.verified(ctx, ref, r.anyone)
		if askedErr != nil {
			return askedErr
		}

		if unverified != "" {
			return fmt.Errorf("verify the provenance of %s: %s", ref, unverified)
		}

		image.Refused = tags.RuleSigner
		image.Why = "another than the release's workflow signed its provenance: " + why

		return nil
	}

	if image.Commits, err = tags.Commits(envelopes, r.source); err != nil {
		image.Refused, image.Why = tags.RuleSource, err.Error()
	}

	return nil
}

// verified returns the envelopes of the provenance of ref, an image by digest, that cosign
// verifies under flags, or why it verifies none.
func (r *releases) verified(
	ctx context.Context, ref string, flags []string,
) (envelopes, why string, err error) {
	envelopes, why, err = r.cosignSays(ctx, r.cosign, slices.Concat(
		[]string{"verify-attestation", "--type=" + provenanceType}, flags, []string{ref}))
	if err != nil {
		return "", "", fmt.Errorf("verify the provenance of %s: %w", ref, err)
	}

	return envelopes, why, nil
}

// cosignSays returns what cosign in ctr prints when run with args, or why it verifies
// nothing.
func (*releases) cosignSays(
	ctx context.Context, ctr *dagger.Container, args []string,
) (printed, why string, err error) {
	ended, err := ctr.WithExec(args, dagger.ContainerWithExecOpts{
		UseEntrypoint: true, Expect: core.ReturnTypeAny,
	}).Sync(ctx)
	if err != nil {
		return "", "", err
	}

	code, err := ended.ExitCode(ctx)
	if err != nil {
		return "", "", err
	}

	if code == 0 {
		printed, err = ended.Stdout(ctx)

		return printed, "", err
	}

	said, err := ended.Stderr(ctx)
	if err != nil {
		return "", "", err
	}

	return "", cmp.Or(strings.TrimSpace(said), fmt.Sprintf("cosign exited with %d", code)), nil
}

// releasesTable returns the releases compared as a Markdown table: the commit that the tag of
// each names, whether it carries the archive of its source, and how many images it has. The
// names of the unpublished follow.
func releasesTable(compared []tags.Release, unpublished []string) string {
	var b strings.Builder

	b.WriteString("| Release | Commit its tag names | Source | Images |\n" +
		"| :-- | :-- | :-- | --: |\n")

	for i := range compared {
		one, source := &compared[i], "signed"

		switch {
		case one.Archive == nil:
			source = "older than its archive"
		case one.Archive.Refused != "":
			source = "refused"
		}

		fmt.Fprintf(&b, "| %s | %s | %s | %d |\n",
			one.Version, cmp.Or(one.Commit, "no tag"), source, len(one.Images))
	}

	for _, name := range unpublished {
		fmt.Fprintf(&b, "\nNo public image: `%s`\n", name)
	}

	return b.String()
}
