// Package main is a Dagger module that checks signatures with cosign's
// verification code.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/sigstore/sigstore-go/pkg/root"

	"dagger/cosign-validate/internal/dagger"
)

// CosignValidate checks signatures with cosign's verification code.
type CosignValidate struct{}

// signaturesFiles is what Signatures reads: the pins and the rendered nodes,
// .gitattributes, which says which files are generated, and the signatures and
// transparency log, which change with no change here.
var signaturesFiles = declaration.Files{
	Inputs:  slices.Concat(khrespins.Patterns, []string{declaration.AttributesFiles}),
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
//
// It keeps a receipt: what it examined is each pinned image, by its package
// URL, each release asset and archive, by its URL, and each rendered node; what
// it found is a result each, at the pin, or at the node for an image the node
// pins. A registry, release host or trusted root that cannot be reached is why
// it could not run.
// +check
func (*CosignValidate) Signatures(ctx context.Context, ws *dagger.Workspace) error {
	src := signaturesFiles.Source(ws)
	v := newVerifier()

	return keep(ctx, "cosign-validate signatures", func(run *sarif.Run) error {
		pinned, pinFindings, err := v.pins(ctx, src)
		if err != nil {
			return err
		}

		nodes, nodeFindings, err := v.nodes(ctx, src)
		if err != nil {
			return err
		}

		for _, p := range pinned {
			outcome.Reported(run, p.kind, p.uri)
		}

		outcome.Reported(run, outcome.KindFile, nodes...)
		judge(run, slices.Concat(pinFindings, nodeFindings))

		return nil
	})
}

// newVerifier returns a verifier that fetches Sigstore's trusted root once,
// when it first needs it.
func newVerifier() *verifier {
	return &verifier{
		trusted: sync.OnceValues(func() (root.TrustedMaterial, error) {
			trusted, err := root.FetchTrustedRoot()
			if err != nil {
				return nil, fmt.Errorf("%w: %w", errTrustedRoot, err)
			}

			return trusted, nil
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

// nodes verifies every image a rendered Talos node names, as fleet.Images
// finds them, against that node's own ImageVerificationConfig, with the code a
// Talos node uses, ported in talos.go: the first rule whose glob matches the
// image's registry and repository decides; skip passes and deny fails; a
// keyless or public key rule is verified as Talos verifies it, from Sigstore
// bundle referrers, a bundle tag or a legacy signature, in that order; an image
// no rule matches is allowed, as on the node. An image a node leaves to Talos's
// default is not among them. It returns the nodes, and each image a node's rule
// rejects, at the node.
func (v *verifier) nodes(
	ctx context.Context, src *dagger.Directory,
) (examined []string, found []finding, err error) {
	nodes, err := fleet.AllRenderedFiles(ctx, src)
	if err != nil {
		return nil, nil, err
	}

	for _, n := range nodes {
		contents, readErr := src.File(n).Contents(ctx)
		if readErr != nil {
			return nil, nil, fmt.Errorf("read %s: %w", n, readErr)
		}

		rules, _, parseErr := policy.Parse(contents)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", n, parseErr)
		}

		// Of either form of configuration, where Parse reads the documents alone.
		images, imagesErr := fleet.Images(contents)
		if imagesErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", n, imagesErr)
		}

		for _, image := range images {
			r, ok := policy.Match(rules, image)
			if !ok {
				continue
			}

			var rejected error
			if verifyErr := v.image(ctx, r, image); verifyErr != nil {
				rejected = fmt.Errorf("%s: %w", image, verifyErr)
			}

			more, sortErr := sorted(n, ruleRejects, rejected)
			if sortErr != nil {
				return nil, nil, fmt.Errorf("%s: %w", n, sortErr)
			}

			found = append(found, more...)
		}

		examined = append(examined, n)
	}

	return examined, found, nil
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
