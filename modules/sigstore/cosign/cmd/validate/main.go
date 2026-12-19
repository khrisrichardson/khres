// Package main is a Dagger module that checks signatures with cosign's
// verification code.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"github.com/sigstore/sigstore-go/pkg/root"

	"dagger/cosign-validate/internal/dagger"
)

// CosignValidate checks signatures with cosign's verification code.
type CosignValidate struct{}

// signaturesFiles is what Signatures reads: the pins and the rendered nodes,
// .gitattributes, which says which files are generated, and the signatures and
// transparency log, which change with no change here.
var signaturesFiles = declaration.Files{
	Inputs:  slices.Concat(khrespins.Patterns, []string{declaration.Attributes}),
	Network: true,
}

// Signatures fails when a pin or a node's image is not signed by whom it must be.
//
// Who must sign is declared, never inferred from a signature, since anyone can
// sign anything keylessly as themselves. It is declared in two places, both in
// the format of Talos's ImageVerificationConfig:
//
//   - the workspace's own ImageVerificationConfig, found by its kind wherever
//     the workspace keeps it, for every image and GitHub release asset a
//     setter pins anywhere in the workspace (see pins.go). Each must be pinned
//     by digest, the one immutable reference, and be governed by a rule.
//   - each rendered Talos node's own ImageVerificationConfig, for every image the
//     node's configuration pins (see nodes): the node enforces it on every pull,
//     so a pin no node would accept fails here, before it lands.
//
// Each digest is verified once against each distinct rule that governs it, with
// Sigstore's trusted root fetched once for the run, as a node keeps it. An
// install then needs only the pinned digest: the engine refuses a download whose
// content does not match it.
// +check
func (*CosignValidate) Signatures(ctx context.Context, ws *dagger.Workspace) error {
	src := signaturesFiles.Source(ws)
	v := newVerifier()

	return errors.Join(v.pins(ctx, src), v.nodes(ctx, src))
}

// newVerifier returns a verifier that fetches Sigstore's trusted root once,
// when it first needs it.
func newVerifier() *verifier {
	return &verifier{
		trusted: sync.OnceValues(func() (root.TrustedMaterial, error) {
			return root.FetchTrustedRoot()
		}),
		checked: map[verified]error{},
	}
}

// verifier verifies references against rules, each pair once.
type verifier struct {
	trusted func() (root.TrustedMaterial, error)
	checked map[verified]error
}

// verified is a reference verified against what a rule checks: two rules that
// check the same thing, from different nodes or lines, are one.
type verified struct {
	ref, image                            string
	skip, deny, keyless, publicKey        bool
	issuer, subject, subjectRegex, pubKey string
}

// key returns what verifying ref against r depends on.
func key(r policy.Rule, ref string) verified {
	k := verified{ref: ref, image: r.Image, skip: r.Skip, deny: r.Deny}
	if r.Keyless != nil {
		k.keyless = true
		k.issuer, k.subject, k.subjectRegex = r.Keyless.Issuer, r.Keyless.Subject, r.Keyless.SubjectRegex
	}

	if r.PublicKey != nil {
		k.publicKey, k.pubKey = true, r.PublicKey.Certificate
	}

	return k
}

// image verifies the image ref against r, once.
func (v *verifier) image(ctx context.Context, r policy.Rule, ref string) error {
	k := key(r, ref)
	if err, seen := v.checked[k]; seen {
		return err
	}

	err := applyRule(ctx, r, ref, v.trusted)
	v.checked[k] = err

	return err
}

// nodes verifies every image a rendered Talos node pins against that node's
// own ImageVerificationConfig, with the code a Talos node uses, ported in
// talos.go: the first rule whose glob matches the image's registry and
// repository decides; skip passes and deny fails; a keyless or public key rule
// is verified as Talos verifies it, from Sigstore bundle referrers, a bundle
// tag or a legacy signature, in that order; an image no rule matches is
// allowed, as on the node.
func (v *verifier) nodes(ctx context.Context, src *dagger.Directory) error {
	nodes, err := fleet.AllRenderedFiles(ctx, src)
	if err != nil {
		return err
	}

	var errs []error

	for _, n := range nodes {
		contents, err := src.File(n).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", n, err)
		}

		rules, images, err := policy.Parse(contents)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}

		for _, image := range images {
			r, ok := policy.Match(rules, image)
			if !ok {
				continue
			}

			if err := v.image(ctx, r, image); err != nil {
				errs = append(errs, fmt.Errorf("%s: %s: %w", n, image, err))
			}
		}
	}

	return errors.Join(errs...)
}

// applyRule applies rule r to image, as a Talos node does; see talos.go.
func applyRule(
	ctx context.Context, r policy.Rule, image string, trusted func() (root.TrustedMaterial, error),
) error {
	switch {
	case r.Skip:
		return nil
	case r.Deny:
		return fmt.Errorf("denied by the rule for %s", r.Image)
	}

	co, err := checkOpts(r, trusted)
	if err != nil {
		return fmt.Errorf("the rule for %s: %w", r.Image, err)
	}

	if _, err := verifyImage(ctx, image, co); err != nil {
		return fmt.Errorf("the rule for %s: %w", r.Image, err)
	}

	return nil
}
