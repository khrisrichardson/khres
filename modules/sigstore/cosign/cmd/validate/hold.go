// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"dagger/cosign-validate/internal/dagger"
)

// UnverifiedPin is a setter whose value pins an image or a GitHub release
// asset that the rule governing it rejects.
type UnverifiedPin struct {
	// Setter is the setter, between ${ and }.
	Setter string
	// Reason is why the rule rejects what it pins.
	Reason string
}

// Unverified returns the setters, of those named, whose values in source pin
// an image or a GitHub release asset that a rule governing it rejects,
// as Signatures verifies it. A pin transformer asks before it moves a pin, so
// that a release its rule rejects, such as one published unsigned, is not
// pinned. A value whose template writes an image around its setters, as
// registry.k8s.io/kube-apiserver:${https://github.com/kubernetes/kubernetes.git}
// does, counts against each setter it names.
func (v *CosignValidate) Unverified(
	ctx context.Context,
	// The workspace's pins and the policy files, as they would be.
	source *dagger.Directory,
	// The setters to verify the values of.
	names []string,
) ([]UnverifiedPin, error) {
	ctx, err := v.loggedIn(ctx)
	if err != nil {
		return nil, err
	}

	rules, err := rulesOf(ctx, source)
	if err != nil {
		return nil, err
	}

	pins, err := khrespins.Read(ctx, directory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	found, err := candidates(pins, names)
	if err != nil {
		return nil, err
	}

	return newVerifier().unverified(ctx, rules, found), nil
}

// ImageRejection returns why a rule of source that governs image
// rejects it, or nothing when each accepts it, as Signatures verifies it.
//
// An image no rule governs is rejected, as Signatures rejects it. It fails when
// the image cannot be verified, such as when its registry cannot be reached,
// since what was not read is neither accepted nor rejected. A lookup that moves
// a pin to a new image asks before it does.
// +cache="session"
func (v *CosignValidate) ImageRejection(
	ctx context.Context,
	// The workspace's policy files, and .gitattributes.
	source *dagger.Directory,
	// The image, by its tag and digest, as registry/repository:tag@sha256:digest.
	image string,
) (string, error) {
	if _, err := name.NewDigest(image); err != nil {
		return "", fmt.Errorf("the image must be named by its digest: %w", err)
	}

	ctx, err := v.loggedIn(ctx)
	if err != nil {
		return "", err
	}

	rules, err := rulesOf(ctx, source)
	if err != nil {
		return "", err
	}

	return rejection(newVerifier().pinnedRef(ctx, rules, policy.Repository(image), image))
}

// ReleaseFileRejection returns why a rule of source that governs a file
// of a GitHub release rejects it, or nothing when each accepts it, as
// Signatures verifies it.
//
// It says what ImageRejection says of an image, and fails when it does: a file no
// rule governs is rejected, and one that could not be verified is neither.
// +cache="session"
func (*CosignValidate) ReleaseFileRejection(
	ctx context.Context,
	// The workspace's policy files, and .gitattributes.
	source *dagger.Directory,
	// The repository on GitHub, as owner/name.
	repository string,
	// The release's tag.
	tag string,
	// The file's name.
	file string,
	// The file's digest, as sha256:<hex>.
	digest string,
) (string, error) {
	owner, repo, _ := strings.Cut(repository, "/")
	if !asset.ValidOwner(owner) || !asset.ValidRepo(repo) || !asset.ValidName(file) {
		return "", fmt.Errorf("%s of %s names no file of a GitHub release", file, repository)
	}

	rules, err := rulesOf(ctx, source)
	if err != nil {
		return "", err
	}

	return rejection(newVerifier().release(ctx, rules, &asset.Asset{
		Owner: owner, Repo: repo, Name: file, Tag: tag, Digest: digest,
	}))
}

// ArchiveRejection returns why a rule of source that governs an archive
// released outside GitHub rejects it, or nothing when each accepts it, as
// Signatures verifies it: only a rule that skips it does, since no Sigstore bundle is
// looked for beside it.
//
// It says what ImageRejection says of an image: an archive no rule governs is
// rejected.
// +cache="session"
func (*CosignValidate) ArchiveRejection(
	ctx context.Context,
	// The workspace's policy files, and .gitattributes.
	source *dagger.Directory,
	// The archive's address in the newest release, as a pin's setter names it.
	address string,
) (string, error) {
	governed, ok := policy.ArchiveSource(address)
	if !ok {
		return "", fmt.Errorf("%s names no archive a rule can govern", address)
	}

	rules, err := rulesOf(ctx, source)
	if err != nil {
		return "", err
	}

	return rejection(archive(rules, governed))
}

// unverified returns each setter that writes one of found that a rule governing it rejects, or that
// could not be verified, in order, with why the first of those is not verified.
func (v *verifier) unverified(
	ctx context.Context, rules []policy.Rule, found []candidate,
) []UnverifiedPin {
	reasons := map[string]string{}

	for _, c := range found {
		var err error
		if c.asset != nil {
			err = v.release(ctx, rules, c.asset)
		} else {
			err = v.pinned(ctx, rules, c.image, []string{c.ref})
		}

		if err == nil {
			continue
		}

		for _, s := range c.setters {
			if _, seen := reasons[s]; !seen {
				reasons[s] = err.Error()
			}
		}
	}

	out := make([]UnverifiedPin, 0, len(reasons))
	for _, s := range slices.Sorted(maps.Keys(reasons)) {
		out = append(out, UnverifiedPin{Setter: s, Reason: reasons[s]})
	}

	return out
}

// rejection returns what verifying an image or a file returned as why its rule rejects
// it, or as the error that it could not be verified.
func rejection(err error) (string, error) {
	switch {
	case err == nil:
		return "", nil
	case unreachable(err):
		return "", err
	default:
		return err.Error(), nil
	}
}

// rulesOf returns the rules of source's policy files, in order.
func rulesOf(ctx context.Context, source *dagger.Directory) ([]policy.Rule, error) {
	files, err := policy.Files(ctx, source)
	if err != nil {
		return nil, err
	}

	return policy.Read(files, func(file string) (string, error) {
		return source.File(file).Contents(ctx)
	})
}

// candidate is an image reference or a release asset a value pins, with the
// setters, of those asked about, that write it.
type candidate struct {
	image, ref string
	asset      *asset.Asset
	setters    []string
}

// candidates returns what the values of pins pin for the setters names: each
// image reference by digest whose template names one of them, once, and each
// release asset a setter of names pins, with the setters beside it, such as
// its ?asset setter, that say which file it is.
func candidates(pins []khrespins.Pin, names []string) ([]candidate, error) {
	var out []candidate

	refs := map[string]int{}

	for i := range pins {
		named := slices.DeleteFunc(setters.Names(pins[i].Template), func(s string) bool {
			return !slices.Contains(names, s)
		})
		if len(named) == 0 {
			continue
		}

		image, ref, ok := policy.Image(&pins[i])
		if !ok || ref == "" {
			continue
		}

		if j, seen := refs[ref]; seen {
			for _, s := range named {
				if !slices.Contains(out[j].setters, s) {
					out[j].setters = append(out[j].setters, s)
				}
			}

			continue
		}

		refs[ref] = len(out)
		out = append(out, candidate{image: image, ref: ref, setters: named})
	}

	for _, name := range names {
		pinned := map[string]string{}

		for i := range pins {
			if pins[i].Setter == name || strings.HasPrefix(pins[i].Setter, name+"?asset") {
				pinned[pins[i].Setter] = pins[i].Pinned()
			}
		}

		if _, ok := pinned[name]; !ok {
			continue
		}

		assets, err := asset.PinnedAssets(pinned)
		if err != nil {
			return nil, err
		}

		for i := range assets {
			out = append(out, candidate{asset: &assets[i], setters: []string{name}})
		}
	}

	return out, nil
}
