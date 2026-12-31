// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"dagger/cosign-validate/internal/dagger"
)

// pins verifies every image and GitHub release asset a YAML or Go file of src
// pins, by its marker, outside examples/, against the rules of the policy files that govern
// it, as policy.Files finds them, and holds each CodeRabbit release archive
// to a rule that skips it.
// Unlike a node, which allows an image no rule matches, this fails on one: an
// unsigned image needs a rule that skips it, with a comment saying why.
// It returns what it verified, each image by its package URL and each asset
// and archive by its URL, and what it found, a finding each, at its pin.
func (v *verifier) pins(
	ctx context.Context, src *dagger.Directory,
) (examined []input, found []finding, err error) {
	rules, err := rulesOf(ctx, src)
	if err != nil {
		return nil, nil, err
	}

	all, err := khrespins.Marked(ctx, directory.Tree{Directory: src})
	if err != nil {
		return nil, nil, err
	}

	refs, err := policy.ImageRefs(all)
	if err != nil {
		return nil, nil, err
	}

	if len(refs) == 0 {
		return nil, nil, errors.New("no image is pinned; the search must be wrong")
	}

	// add records what verifying uri returned, by otherwise when its rule
	// rejects it.
	add := func(kind outcome.Kind, uri, otherwise string, verifyErr error) error {
		examined = append(examined, input{kind, uri})

		more, sortErr := sorted(uri, otherwise, verifyErr)
		found = append(found, more...)

		return sortErr
	}

	var errs []error

	for _, image := range slices.Sorted(maps.Keys(refs)) {
		if len(refs[image]) == 0 {
			errs = append(errs, add(outcome.KindContainerImage, imagePURL(image, ""), ruleNoDigest,
				noDigest(image)))

			continue
		}

		for _, ref := range refs[image] {
			errs = append(errs, add(outcome.KindContainerImage, imagePURL(image, ref), ruleRejects,
				v.pinnedRef(ctx, rules, image, ref)))
		}
	}

	assets, err := policy.ReleaseAssets(all)
	if err != nil {
		return nil, nil, err
	}

	for i := range assets {
		errs = append(errs, add(outcome.KindDownload, assets[i].URL(), ruleRejects,
			v.release(ctx, rules, &assets[i])))
	}

	for _, source := range policy.Archives(all) {
		errs = append(errs, add(outcome.KindDownload, "https://"+source, ruleArchiveSkip,
			archive(rules, source)))
	}

	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}

	return examined, found, nil
}

// archive fails unless each rule that governs source, a release
// directory policy.Archives names, skips it: such a host publishes no Sigstore
// bundle beside an archive, so no signer can be verified, and only a rule that
// says so, with a comment saying why, lets its pinned digest stand alone.
func archive(rules []policy.Rule, source string) error {
	governing := policy.Governors(rules, source)
	if len(governing) == 0 {
		return noRuleError{fmt.Sprintf("no %s rule governs %s: add one skipping it, "+
			"with a comment saying why", policy.Kind, source)}
	}

	for _, r := range governing {
		if !r.Skip {
			return fmt.Errorf("the rule of %s for %s must skip it: its host publishes "+
				"no Sigstore bundle beside an archive, so no signer can be verified", r.File, source)
		}
	}

	return nil
}

// noDigest says that image is pinned by no digest.
func noDigest(image string) error {
	return fmt.Errorf("%s is pinned by no digest, so the pin is not immutable", image)
}

// pinned verifies every reference image is pinned to against the rules
// that govern it, failing when there is none or no reference is by digest.
func (v *verifier) pinned(
	ctx context.Context, rules []policy.Rule, image string, refs []string,
) error {
	if len(refs) == 0 {
		return noDigest(image)
	}

	var errs []error
	for _, ref := range refs {
		errs = append(errs, v.pinnedRef(ctx, rules, image, ref))
	}

	return errors.Join(errs...)
}

// pinnedRef verifies ref, image's reference by digest, against each rule that
// governs it, failing with a noRuleError when there is none.
func (v *verifier) pinnedRef(
	ctx context.Context, rules []policy.Rule, image, ref string,
) error {
	governing := policy.Governors(rules, ref)
	if len(governing) == 0 {
		return noRuleError{fmt.Sprintf("no %s rule governs %s: add one naming its signer, "+
			"or skipping it with a comment saying why", policy.Kind, image)}
	}

	var errs []error

	for _, r := range governing {
		if err := v.image(ctx, r, ref); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ref, err))
		}
	}

	return errors.Join(errs...)
}
