// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/cosign"
	"dagger/validate/registry"
	"dagger/validate/release/tags"
)

const (
	// releaseTagsCheck is what PlantedReleases controls, by DAG link.
	releaseTagsCheck = "dag://#Validate.releaseTags"

	// plantedSource is the repository the planted releases are of, and plantedRelease the
	// release that each planted image is of.
	plantedSource, plantedRelease = "https://example.com/planted", "v1.0.0"
	// signerKey and otherKey are the directories of the key that must sign the planted
	// provenance and of another, and keyName the name of each in cosign's files.
	signerKey, otherKey, keyName = "/signer", "/other", "cosign"
	// plantedSigning is a signing config that names no service.
	plantedSigning = "/signing-config.json"
)

// PlantedReleases fails when ReleaseTags misses a planted problem in a release.
//
// It fails too when ReleaseTags reports releases with none, or passes ones it cannot judge.
//
// It plants a Git repository's tags and a registry of images, which last as long as the
// check, and signs the images' provenance with keys made for it. So nothing leaves the
// engine, and it says nothing of what only a real release has: that cosign tells one
// workflow's signature from another's.
//
// Its receipt examines ReleaseTags, by its DAG link, and finds each control that did not
// end as it must.
// +check
func (*Validate) PlantedReleases(ctx context.Context) (err error) {
	version, versionErr := module.Version(ctx)

	host, err := registry.Host()
	if err != nil {
		return err
	}

	images, err := registry.Serve(ctx, host)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, images.Close()) }()

	// It answers that it is a registry, and refuses anything else.
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/" {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer refusing.Close()

	controls, plantErr := releaseTagsControls(
		ctx, images.Address, strings.TrimPrefix(refusing.URL, "http://"))

	return control.Check(ctx, "validate planted-releases", version,
		errors.Join(versionErr, plantErr), controls...)
}

// releaseTagsControls plants images in the registry at address and returns the controls of
// ReleaseTags on them, and on the registry at refusing, which refuses to say what it has.
func releaseTagsControls(
	ctx context.Context, address, refusing string,
) ([]control.Control, error) {
	built, another := strings.Repeat("a", 40), strings.Repeat("b", 40) //nolint:mnd // of a commit

	signed, fork, stranger, unsigned :=
		address+"/signed", address+"/fork", address+"/stranger", address+"/unsigned"
	absent := address + "/absent"
	tool := withKeys(cosign.New().Ctr())

	group, planting := errgroup.WithContext(ctx)
	plant := func(image, source, dir string) {
		group.Go(func() error { return plantImage(planting, tool, image, source, built, dir) })
	}

	plant(signed, plantedSource, signerKey)
	plant(fork, plantedSource+"-fork", signerKey)
	plant(stranger, plantedSource, otherKey)
	plant(unsigned, "", "")

	if err := group.Wait(); err != nil {
		return nil, err
	}

	// says returns what a release says it published: images, each by its digest.
	says := func(images ...string) func() ([]string, error) {
		return func() ([]string, error) {
			listed := make([]string, len(images))
			for i, image := range images {
				listed[i] = image + "@sha256:0"
			}

			return listed, nil
		}
	}
	fails := func(why string) func() ([]string, error) {
		return func() ([]string, error) { return nil, errors.New(why) }
	}

	// on returns a run of ReleaseTags on the one image, on a repository whose tags name
	// commits, or on none, and on a release that published what published returns.
	on := func(
		image string, commits map[string]string, published func() ([]string, error),
	) func(context.Context) error {
		return func(ctx context.Context) error {
			git := httptest.NewServer(tags.Remote(commits))
			defer git.Close()

			at := git.URL
			if commits == nil {
				at = "http://" + address + "/no-repository"
			}

			_, err := (&releases{
				remote: at, source: plantedSource, since: plantedRelease, cosign: tool,
				built: func(context.Context) ([]string, error) { return []string{image}, nil },
				listed: func(_ context.Context, tag string) ([]string, error) {
					if tag != plantedRelease {
						return nil, errors.New(noRelease)
					}

					return published()
				},
				signer: verifiedBy(signerKey), anyone: verifiedBy(otherKey),
			}).compare(ctx)

			return err
		}
	}

	const later, noProvenance = "v1.1.0", "the release has no provenance"

	ref, tagged := tags.Ref(plantedRelease), map[string]string{plantedRelease: built}
	ends := func(
		want outcome.Outcome, input, at, says string, run func(context.Context) error,
	) control.Control {
		return control.Control{
			Check: releaseTagsCheck, //nolint:daggercontrol // ReleaseTags runs at night, as no check
			Input: input, Want: want, At: at, Says: says, Run: run,
		}
	}

	return []control.Control{
		ends(outcome.Findings, "a tag moved to another commit", ref, tags.RuleMoved,
			on(signed, map[string]string{plantedRelease: another}, says(signed))),
		ends(outcome.Findings, "a release whose tag was deleted", ref, tags.RuleMissing,
			on(signed, map[string]string{}, says(signed))),
		ends(outcome.Findings, "a tag that no image has", tags.Ref(later), tags.RuleNoImages,
			on(signed, map[string]string{plantedRelease: built, later: another}, says(signed))),
		ends(outcome.Findings, "a published image that the registry lost", ref,
			tags.RuleImageMissing, on(signed, tagged, says(signed, absent))),
		ends(outcome.Findings, "an image with no provenance", ref, tags.RuleNoProvenance,
			on(unsigned, tagged, says(unsigned))),
		ends(outcome.Findings, "provenance that somebody else signed", ref, tags.RuleSigner,
			on(stranger, tagged, says(stranger))),
		ends(outcome.Findings, "provenance of another repository", ref, tags.RuleSource,
			on(fork, tagged, says(fork))),
		ends(outcome.Clean, "a tag that names the commit its image was built from", ref, "",
			on(signed, tagged, says(signed))),
		ends(outcome.CouldNotRun, "images whose release is gone", "",
			errUnlisted.Error(), on(signed, tagged, fails(noRelease))),
		ends(outcome.CouldNotRun, "a release that carries no provenance", "", noProvenance,
			on(signed, tagged, fails(noProvenance))),
		ends(outcome.CouldNotRun, "a registry that refuses to say what it has", "",
			tags.ErrRefused.Error(), on(refusing+"/tool", tagged, says(refusing+"/tool"))),
		ends(outcome.CouldNotRun, "a registry with no image to read", "",
			tags.ErrUnpublished.Error(), on(absent, tagged, says(absent))),
		ends(outcome.CouldNotRun, "a repository that is not there", "", "list the tags of",
			on(signed, nil, says(signed))),
	}, nil
}

// withKeys returns ctr, of cosign, with a key pair in each of signerKey and otherKey, and a
// signing config that names no service.
func withKeys(ctr *dagger.Container) *dagger.Container {
	entrypoint := dagger.ContainerWithExecOpts{UseEntrypoint: true}

	ctr = ctr.WithEnvVariable("COSIGN_PASSWORD", "").
		WithExec([]string{"signing-config", "create", "--out", plantedSigning}, entrypoint)
	for _, dir := range []string{signerKey, otherKey} {
		ctr = ctr.WithWorkdir(dir).WithExec([]string{"generate-key-pair"}, entrypoint)
	}

	return ctr
}

// verifiedBy returns the flags that have cosign accept what the key in dir signed.
func verifiedBy(dir string) []string {
	return []string{"--key=" + dir + "/" + keyName + ".pub", "--insecure-ignore-tlog"}
}

// plantImage pushes a new image as plantedRelease of image, with provenance that names
// commit of source, signed with the key in dir. With no dir it has none.
func plantImage(
	ctx context.Context, tool *dagger.Container, image, source, commit, dir string,
) error {
	tag, err := name.NewTag(image + ":" + plantedRelease)
	if err != nil {
		return fmt.Errorf("name a planted image: %w", err)
	}

	contents, err := random.Image(1, 1)
	if err != nil {
		return fmt.Errorf("make a planted image: %w", err)
	}

	if err = remote.Write(tag, contents, remote.WithContext(ctx)); err != nil {
		return fmt.Errorf("push a planted image: %w", err)
	}

	if dir == "" {
		return nil
	}

	digest, err := contents.Digest()
	if err != nil {
		return fmt.Errorf("read a planted image's digest: %w", err)
	}

	predicate, err := json.Marshal(map[string]any{
		"buildDefinition": map[string]any{
			"buildType": plantedSource,
			"resolvedDependencies": []any{map[string]any{
				"uri": "git+" + source + "@refs/heads/main", "digest": map[string]string{"gitCommit": commit},
			}},
		},
		"runDetails": map[string]any{"builder": map[string]string{"id": plantedSource}},
	})
	if err != nil {
		return fmt.Errorf("write a planted provenance: %w", err)
	}

	const at = "/provenance.json"

	_, err = tool.WithNewFile(at, string(predicate)).
		WithExec([]string{
			"attest", "--yes", "--type=slsaprovenance1", "--predicate=" + at,
			"--key=" + dir + "/" + keyName + ".key", "--signing-config=" + plantedSigning,
			tag.Digest(digest.String()).String(),
		}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Sync(ctx)
	if err != nil {
		return fmt.Errorf("sign the provenance of %s: %w", tag, declaration.Explain(err))
	}

	return nil
}
