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
	vulnvalidate "dagger/validate/internal/dagger/clients/vuln-validate"
	"dagger/validate/release/tags"
)

const (
	// firstCompared is the first release whose images were all built from the commit its tag
	// names. Those of v0.1.0 were built from an earlier one.
	firstCompared = "v0.2.0"

	// github is where the repository is, and imagesHost where its images are.
	github, imagesHost = "https://github.com/", "ghcr.io/"
	// imagePrefix starts the name of each image a release publishes.
	imagePrefix = "khres-"
	// publisher is the workflow that signs the provenance of a release's images, as the
	// certificate of its signature names it after the repository, and actionsIssuer who
	// vouches for that.
	publisher     = "/.github/workflows/publish.yaml@refs/heads/main"
	actionsIssuer = "https://token.actions.githubusercontent.com"

	// noRelease is what vuln-validate's released-images says of a tag that no release has. In
	// other words it would end as any failure to read one does, so none would pass by it.
	noRelease = "no such release"
)

// errUnlisted is why the images of a release could not be compared with what it published.
var errUnlisted = errors.New(
	"images have its version, and " + noRelease + " says what it published")

// ReleaseTags fails when the Git tag of a release names another commit than the one its
// images were built from. It returns a Markdown table of the releases it compared.
//
// A release's tag is what a consumer pins, and nothing signs it. Its images carry signed
// provenance, which names the repository, the workflow and the commit. So this lists the
// release tags of the repository and the versions of its images in the registry, from
// v0.2.0 on, and verifies the provenance of each image as publish.yaml's on main. It finds
// a tag that names another commit, one that is gone though images have its version, one that
// no image has, an image that a release says it published and the registry no longer has at
// that version, and an image whose provenance is missing, is of another repository or was
// signed by anyone else. What a release says it published is the subjects of the provenance
// files it carries.
//
// What it cannot see: the version is only the tag of the image, and no part of what is
// signed. Whoever can write both the registry's tags and the repository's could have both
// name an older release, and this would pass. GitHub's rules for this repository forbid the
// second: nobody may move or delete a release's tag there.
//
// It looks for the images that the releases say they published, and for those of the
// functions that the workspace has, which find a release whose tag was deleted. One of
// these that the registry has no public image of, as one no release has published yet, is
// named under the table and left out. It could not run when the registry has none of any, or
// when the registry, the repository, one of its releases or Sigstore cannot be asked.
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
	return (&releases{
		remote: github + repository, source: github + repository, since: firstCompared, nonce: nonce,
		built: func(ctx context.Context) ([]string, error) {
			return builtImages(ctx, declaration.Sources(ws), repository)
		},
		listed: func(ctx context.Context, tag string) ([]string, error) {
			return vulnvalidate.New().ReleasedImages(repository,
				vulnvalidate.VulnValidateReleasedImagesOpts{Tag: tag, Token: token}).Images(ctx)
		},
		cosign: cosign.New().Ctr(),
		signer: []string{
			"--certificate-identity=" + github + repository + publisher,
			"--certificate-oidc-issuer=" + actionsIssuer,
		},
		anyone: []string{"--certificate-identity-regexp=.*", "--certificate-oidc-issuer-regexp=.*"},
	}).compare(ctx)
}

// builtImages returns the names, without a tag, of the images that a release of
// repository from source publishes: one for each KRM function.
func builtImages(
	ctx context.Context, source *dagger.Directory, repository string,
) ([]string, error) {
	functions, err := kustomize.New().Functions(ctx, source)
	if err != nil {
		return nil, err
	}

	if len(functions) == 0 {
		return nil, errNoFunctions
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

// releases is where the releases of a repository are read from, and who signs them.
type releases struct {
	// remote is the address of the Git repository whose tags are compared, and source what
	// provenance calls it.
	remote, source string
	// built returns the images that the next release publishes, without a tag, and listed
	// those that the release at tag says it published, each by its digest.
	built  func(ctx context.Context) ([]string, error)
	listed func(ctx context.Context, tag string) ([]string, error)
	// since is the first release to compare.
	since string
	// cosign is a container of cosign, with whatever file signer and anyone name.
	cosign *dagger.Container
	// signer has cosign accept provenance signed by who must sign it, and anyone by others
	// too, so that provenance somebody else signed is told from what cannot be verified.
	signer, anyone []string
	nonce          string
}

// compare is ReleaseTags of r.
func (r *releases) compare(ctx context.Context) (string, error) {
	table := ""

	err := keep(ctx, "validate release-tags", func(run *sarif.Run) error {
		outcome.Repeat(run, r.nonce)

		commits, err := tags.Tagged(ctx, r.remote)
		if err != nil {
			return err
		}

		compared := tags.Released(slices.Collect(maps.Keys(commits)), r.since)
		maps.DeleteFunc(commits, func(tag, _ string) bool { return !slices.Contains(compared, tag) })

		published, err := r.published(ctx, compared)
		if err != nil {
			return err
		}

		images, unpublished, err := r.inRegistry(ctx, published)
		if err != nil {
			return err
		}

		for i := range images {
			version := images[i].Version
			if commits[version] != "" && published[version] == nil {
				return fmt.Errorf("%s: %w", version, errUnlisted)
			}

			compared = append(compared, version)
		}

		semver.Sort(compared)
		compared = slices.Compact(compared)

		for _, version := range compared {
			outcome.Reported(run, outcome.KindGitRefs, tags.Ref(version))
		}

		judge(run, tags.Compare(commits, images, published))

		table = releasesTable(compared, commits, images, unpublished)

		return nil
	})

	return table, err
}

// published returns the names, without a tag, of the images that each of versions, releases
// that have a tag, says it published. It leaves out a tag that no release has.
func (r *releases) published(
	ctx context.Context, versions []string,
) (map[string][]string, error) {
	named := make([][]string, len(versions))
	group, ctx := errgroup.WithContext(ctx)

	for i, version := range versions {
		group.Go(func() error {
			images, err := r.listed(ctx, version)
			if err != nil && strings.Contains(err.Error(), noRelease) {
				return nil
			}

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
		if named[i] != nil {
			published[version] = named[i]
		}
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

	// The registry and Sigstore are asked anew each run, and the same in one run.
	r.nonce = cmp.Or(r.nonce, time.Now().UTC().Format(time.RFC3339Nano))

	group, ctx := errgroup.WithContext(ctx)

	for i := range images {
		group.Go(func() error { return r.readProvenance(ctx, &images[i]) })
	}

	return images, unpublished, group.Wait()
}

// versions returns the releases that the registry has of each of names, without those that
// it has no public image of. It fails when the registry has none of any, and when it won't
// say.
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

	switch {
	case readable == "" && len(refused) > 0:
		return nil, errors.Join(refused...)
	case readable == "":
		return nil, fmt.Errorf("%s: %w", strings.Join(names, ", "), tags.ErrUnpublished)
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
	ref, attested, err := tags.Attested(ctx, image.Name, image.Version)
	if err != nil {
		return err
	}

	if !attested {
		image.Refused, image.Why = tags.RuleNoProvenance, "nobody signed provenance of it"

		return nil
	}

	envelopes, why, err := r.verified(ctx, ref, r.signer)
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
	ended, err := declaration.WithNonce(r.cosign, r.nonce).
		WithExec(slices.Concat([]string{"verify-attestation", "--type=slsaprovenance1"}, flags,
			[]string{ref}), dagger.ContainerWithExecOpts{
			UseEntrypoint: true, Expect: core.ReturnTypeAny,
		}).
		Sync(ctx)
	if err != nil {
		return "", "", fmt.Errorf("verify the provenance of %s: %w", ref, err)
	}

	code, err := ended.ExitCode(ctx)
	if err != nil {
		return "", "", err
	}

	if code == 0 {
		envelopes, err = ended.Stdout(ctx)

		return envelopes, "", err
	}

	said, err := ended.Stderr(ctx)
	if err != nil {
		return "", "", err
	}

	return "", cmp.Or(strings.TrimSpace(said), fmt.Sprintf("cosign exited with %d", code)), nil
}

// releasesTable returns the releases compared as a Markdown table: the commit each tag of
// commits names, and how many of images have its version. The names of the unpublished
// follow.
func releasesTable(
	compared []string, commits map[string]string, images []tags.Image, unpublished []string,
) string {
	var b strings.Builder

	b.WriteString("| Release | Commit its tag names | Images |\n| :-- | :-- | --: |\n")

	for _, version := range compared {
		count := 0

		for i := range images {
			if images[i].Version == version {
				count++
			}
		}

		fmt.Fprintf(&b, "| %s | %s | %d |\n", version, cmp.Or(commits[version], "no tag"), count)
	}

	for _, name := range unpublished {
		fmt.Fprintf(&b, "\nNo public image: `%s`\n", name)
	}

	return b.String()
}
