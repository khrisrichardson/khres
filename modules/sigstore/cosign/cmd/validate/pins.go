// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"dagger/cosign-validate/internal/dagger"
)

// pins verifies every image and GitHub release asset a setter in src pins,
// outside examples/, against the first rule of the policy files that governs
// it, as policy.Files finds them, and holds each CodeRabbit release archive
// to a rule that skips it.
// Unlike a node, which allows an image no rule matches, this fails on one: an
// unsigned image needs a rule that skips it, with a comment saying why.
func (v *verifier) pins(ctx context.Context, src *dagger.Directory) error {
	files, err := policy.Files(ctx, src)
	if err != nil {
		return err
	}

	rules, err := policy.Read(files, func(file string) (string, error) {
		return src.File(file).Contents(ctx)
	})
	if err != nil {
		return err
	}

	all, err := khrespins.Read(ctx, directory.Tree{Directory: src})
	if err != nil {
		return err
	}

	refs := policy.ImageRefs(all)
	if len(refs) == 0 {
		return errors.New("no image is pinned; the search must be wrong")
	}

	var errs []error
	for _, image := range slices.Sorted(maps.Keys(refs)) {
		errs = append(errs, v.pinned(ctx, rules, image, refs[image]))
	}

	assets, err := policy.ReleaseAssets(all)
	if err != nil {
		return err
	}

	for i := range assets {
		errs = append(errs, v.release(ctx, rules, &assets[i]))
	}

	for _, source := range policy.Archives(all) {
		errs = append(errs, archive(rules, source))
	}

	return errors.Join(errs...)
}

// archive fails unless the first rule that governs source, a release
// directory policy.Archives names, skips it: such a host publishes no Sigstore
// bundle beside an archive, so no signer can be verified, and only a rule that
// says so, with a comment saying why, lets its pinned digest stand alone.
func archive(rules []policy.Rule, source string) error {
	r, ok := policy.Match(rules, source)
	switch {
	case !ok:
		return fmt.Errorf("no rule of %s governs %s: add one skipping it, "+
			"with a comment saying why", policy.File, source)
	case !r.Skip:
		return fmt.Errorf("the rule of %s for %s must skip it: its host publishes "+
			"no Sigstore bundle beside an archive, so no signer can be verified", r.File, source)
	}

	return nil
}

// pinned verifies every reference image is pinned to against the first rule
// that governs it, failing when there is none or no reference is by digest.
func (v *verifier) pinned(
	ctx context.Context, rules []policy.Rule, image string, refs []string,
) error {
	if len(refs) == 0 {
		return fmt.Errorf("%s is pinned by no digest, so the pin is not immutable", image)
	}

	var errs []error

	for _, ref := range refs {
		r, ok := policy.Match(rules, ref)
		if !ok {
			errs = append(errs, fmt.Errorf("no rule of %s governs %s: add one naming its signer, "+
				"or skipping it with a comment saying why", policy.File, image))

			continue
		}

		if err := v.image(ctx, r, ref); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ref, err))
		}
	}

	return errors.Join(errs...)
}
