// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// pins verifies every image and GitHub release asset that all pins, against
// those of rules, the policy files', that govern it, and holds each file pinned
// outside GitHub's releases to a rule that skips it. A pin of an image or a file
// whose purl says nothing a rule can govern is an error, so none is passed over.
// Unlike a node, which allows an image no rule matches, this fails on one: an
// unsigned image needs a rule that skips it, with a comment saying why.
// It returns what it verified, each image by its package URL and each asset
// and archive by its URL, and what it found, a finding each, at its pin.
func (v *verifier) pins(
	ctx context.Context, rules []policy.Rule, all []marker.Pin,
) (examined []input, found []finding, err error) {
	refs, err := policy.ImageRefs(all)
	if err != nil {
		return nil, nil, err
	}

	assets, err := policy.ReleaseAssets(all)
	if err != nil {
		return nil, nil, err
	}

	archives := policy.Archives(all)

	if len(refs)+len(assets)+len(archives) == 0 {
		return nil, nil, errors.New("no image or file is pinned, so this would verify nothing: " +
			"leave it out of what this workspace runs, or pin one")
	}

	// add records what verifying uri returned, by otherwise when its rule
	// rejects it. of is what the rules that govern it match.
	add := func(kind outcome.Kind, uri, of, otherwise string, verifyErr error) error {
		examined = append(examined, input{kind, uri, skippedBy(rules, of)})

		more, sortErr := sorted(uri, otherwise, verifyErr)
		found = append(found, more...)

		return sortErr
	}

	var errs []error

	for _, image := range slices.Sorted(maps.Keys(refs)) {
		if len(refs[image]) == 0 {
			errs = append(errs, add(outcome.KindContainerImage, imagePURL(image, ""), image,
				ruleNoDigest, noDigest(image)))

			continue
		}

		for _, ref := range refs[image] {
			errs = append(errs, add(outcome.KindContainerImage, imagePURL(image, ref), ref,
				ruleRejects, v.pinnedRef(ctx, rules, image, ref)))
		}
	}

	for i := range assets {
		errs = append(errs, add(outcome.KindDownload, assets[i].URL(),
			assets[i].Repository(), ruleRejects, v.release(ctx, rules, &assets[i])))
	}

	for _, source := range archives {
		errs = append(errs, add(outcome.KindDownload, "https://"+source, source,
			ruleArchiveSkip, archive(rules, source)))
	}

	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}

	return examined, found, nil
}

// skippedBy returns the policy files whose rules skip of, what a pin's rules match, and none when
// a rule of any asks for its signature, or none governs it.
func skippedBy(rules []policy.Rule, of string) []string {
	var files []string

	// Governors leaves out a rule that skips when another doesn't.
	for _, r := range policy.Governors(rules, of) {
		if r.Skip {
			files = append(files, r.File)
		}
	}

	return files
}

// An idle is a policy file of which rules match no pin, and that doesn't ask to have such rules
// dropped.
type idle struct {
	file  string
	rules int
}

// idles returns each policy file, of those that rules are read from, that has a rule that governs
// none of pins and that doesn't have policy.KeptLine at its top, so the rule stays: one
// for an image that only a node pulls, or one that was forgotten.
func idles(
	rules []policy.Rule, pins []marker.Pin, read func(file string) (string, error),
) ([]idle, error) {
	refs, err := policy.Refs(pins)
	if err != nil {
		return nil, err
	}

	governs := map[string]int{}
	for _, r := range policy.Governing(rules, refs) {
		governs[r.File]++
	}

	all := map[string]int{}
	for _, r := range rules {
		all[r.File]++
	}

	var found []idle

	for _, file := range slices.Sorted(maps.Keys(all)) {
		if all[file] == governs[file] {
			continue
		}

		contents, err := read(file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		if !policy.Kept(contents) {
			found = append(found, idle{file, all[file] - governs[file]})
		}
	}

	return found, nil
}

// archive fails unless each rule that governs source, which policy.Archives names,
// skips it: no Sigstore bundle is looked for beside a file outside GitHub's
// releases, so no signer can be verified, and only a rule that says so, with a
// comment saying why, lets its pinned digest stand alone.
func archive(rules []policy.Rule, source string) error {
	governing := policy.Governors(rules, source)
	if len(governing) == 0 {
		return noRuleError{fmt.Sprintf("no %s rule governs %s: add one skipping it, "+
			"with a comment saying why", policy.Kind, source)}
	}

	for _, r := range governing {
		if !r.Skip {
			return fmt.Errorf("the rule of %s for %s must skip it: no Sigstore bundle is "+
				"looked for outside GitHub's releases, so no signer can be verified", r.File, source)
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
