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
)

// ReleaseTags fails when the Git tag of a release names another commit than the one its
// images were built from. It returns a Markdown table of the releases it compared.
//
// A release's tag is what a consumer pins, and nothing signs it. Its images carry signed
// provenance, which names the repository, the workflow and the commit. So this lists the
// release tags of the repository and the versions of its images in the registry, from
// v0.2.0 on, and verifies the provenance of each image as publish.yaml's on main. It finds
// a tag that names another commit, one that is gone though images have its version, one that
// no image has, and an image whose provenance is missing, is of another repository or was
// signed by anyone else.
//
// What it cannot see: the version is only the tag of the image, and no part of what is
// signed. Whoever can write both the registry's tags and the repository's could have both
// name an older release, and this would pass. GitHub's rules for this repository forbid the
// second: nobody may move or delete a release's tag there. And an image that the registry
// has lost in every version is only named, as below.
//
// It looks for the images of the functions that the workspace has, and that the repository
// had at each release's commit. One the registry has no public image of, as one no release
// has published yet, is named under the table and left out. It could not run when that is so
// of every one, or when the registry, the repository or Sigstore cannot be asked.
//
// It is not a check, since what it reads changes with no change here.
// +cache="session"
func (*Validate) ReleaseTags(
	ctx context.Context,
	ws *dagger.Workspace,
	// The GitHub repository that makes the releases, as owner/name.
	repository string,
	// A value made for this one run, which its receipt repeats.
	// +optional
	nonce string,
) (string, error) {
	return (&releases{
		remote: github + repository, source: github + repository, since: firstCompared, nonce: nonce,
		images: func(ctx context.Context, commits []string) ([]string, error) {
			return everyImage(ctx, ws, repository, commits)
		},
		cosign: cosign.New().Ctr(),
		signer: []string{
			"--certificate-identity=" + github + repository + publisher,
			"--certificate-oidc-issuer=" + actionsIssuer,
		},
		anyone: []string{"--certificate-identity-regexp=.*", "--certificate-oidc-issuer-regexp=.*"},
	}).compare(ctx)
}

// everyImage returns the names, without a tag, of the images that releases of repository
// publish: those of ws, and those of the repository at each of commits, since a release has
// images of functions that are gone by now.
func everyImage(
	ctx context.Context, ws *dagger.Workspace, repository string, commits []string,
) ([]string, error) {
	remote := core.Git(github + repository)
	sources := make([]*dagger.Directory, 0, 1+len(commits))
	sources = append(sources, declaration.Sources(ws))

	for _, commit := range commits {
		sources = append(sources, remote.Commit(commit).Tree())
	}

	images := make([][]string, len(sources))
	group, ctx := errgroup.WithContext(ctx)

	for i := range sources {
		group.Go(func() (err error) {
			images[i], err = publishedImages(ctx, sources[i], repository)

			return err
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	every := slices.Concat(images...)
	slices.Sort(every)

	return slices.Compact(every), nil
}

// publishedImages returns the names, without a tag, of the images that a release of
// repository from source publishes: one for each KRM function.
func publishedImages(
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
	// images returns the images that releases at commits publish, without a tag.
	images func(ctx context.Context, commits []string) ([]string, error)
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

		images, unpublished, err := r.published(ctx, slices.Sorted(maps.Values(commits)))
		if err != nil {
			return err
		}

		for i := range images {
			compared = append(compared, images[i].Version)
		}

		semver.Sort(compared)
		compared = slices.Compact(compared)

		for _, version := range compared {
			outcome.Reported(run, outcome.KindGitRefs, tags.Ref(version))
		}

		judge(run, tags.Compare(commits, images))

		table = releasesTable(compared, commits, images, unpublished)

		return nil
	})

	return table, err
}

// published returns each image of each release, of which commits are the ones tags name, and
// the names of the images that have none.
func (r *releases) published(
	ctx context.Context, commits []string,
) (images []tags.Image, unpublished []string, err error) {
	names, err := r.images(ctx, commits)
	if err != nil {
		return nil, nil, err
	}

	for _, name := range names {
		versions, err := tags.Versions(ctx, name, r.since)

		switch {
		case errors.Is(err, tags.ErrUnpublished):
			unpublished = append(unpublished, name)
		case err != nil:
			return nil, nil, err
		}

		for _, version := range versions {
			images = append(images, tags.Image{Name: name, Version: version})
		}
	}

	if len(unpublished) == len(names) {
		return nil, nil, fmt.Errorf("%s: %w", strings.Join(names, ", "), tags.ErrUnpublished)
	}

	// The registry and Sigstore are asked anew each run, and the same in one run.
	r.nonce = cmp.Or(r.nonce, time.Now().UTC().Format(time.RFC3339Nano))

	group, ctx := errgroup.WithContext(ctx)

	for i := range images {
		group.Go(func() error { return r.readProvenance(ctx, &images[i]) })
	}

	return images, unpublished, group.Wait()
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
