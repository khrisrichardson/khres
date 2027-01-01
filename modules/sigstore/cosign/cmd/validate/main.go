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

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/login"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/sigstore/sigstore-go/pkg/root"

	"dagger/cosign-validate/internal/dagger"
)

// CosignValidate checks signatures with cosign's verification code.
type CosignValidate struct {
	// +private
	DockerConfig *dagger.Secret

	// +private
	RegistryCertificates *dagger.Directory
}

// New takes the logins and the root certificates that the registries of the images may want.
func New(
	// A Docker configuration, the config.json docker login writes, with the login to
	// each image registry that wants one. Each registry gets its own login alone. Its
	// logins must be in the file: one that a credential helper keeps can't be read here.
	// +optional
	dockerConfig *dagger.Secret,
	// The root certificates of the registries whose own no public authority signed, laid
	// out as Docker's certs.d: a folder for each host, with its port if it has one, as
	// registry.example.com:5000/ca.crt. Each counts for its host alone, beside the public
	// ones. A client's certificate is not supported.
	// +optional
	registryCertificates *dagger.Directory,
) *CosignValidate {
	return &CosignValidate{DockerConfig: dockerConfig, RegistryCertificates: registryCertificates}
}

// signaturesFiles is what Signatures reads: the pins and the rendered nodes,
// .gitattributes, which says which files are generated, and the signatures and
// transparency log, which change with no change here.
var signaturesFiles = declaration.Files{
	Inputs: slices.Concat(khrespins.Patterns,
		[]string{khrespins.MarkedFiles, declaration.AttributesFiles}),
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
//     YAML or Go file of the workspace pins, by its marker (see pins.go). Each must be pinned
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
// A node that names images and has no such policy fails too, since nothing would
// demand a signature of any. One left unverified on purpose says so in its own
// policy, as Talos writes it: a rule for image "*" that skips it, with a comment
// saying why. An image no rule matches, or that one skips, is allowed, as on the
// node, and a note says how many of each node's images are held to a signature.
//
// A note says how many of the pins are, too, when a rule skips any, and names each that one does,
// with the policy file.
//
// It keeps a receipt: what it examined is each pinned image, by its package
// URL, each release asset and archive, by its URL, and each rendered node; what
// it found is a result each, at the pin, or at the node for an image the node
// pins. A registry, release host or trusted root that cannot be reached is why
// it could not run.
// +check
func (v *CosignValidate) Signatures(ctx context.Context, ws *dagger.Workspace) error {
	run := v.signaturesRun(ctx, ws, signaturesFiles)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// SignaturesReport returns the SARIF 2.1.0 log of the run Signatures judges,
// however it ended: clean, with findings, or could not run, which only its
// invocation's executionSuccessful tells apart. A check that passes returns
// nothing, so this is where a caller reads what a clean one examined, and how
// many of each node's images are held to a signature.
func (v *CosignValidate) SignaturesReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. The check runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := v.signaturesRun(ctx, ws, signaturesFiles)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("signatures.sarif", log), nil
}

// loggedIn returns a context whose calls to registries log in with v's logins and trust its
// root certificates.
func (v *CosignValidate) loggedIn(ctx context.Context) (context.Context, error) {
	if v.RegistryCertificates != nil {
		trusted, err := roots.Read(ctx, treedirectory.Tree{Directory: v.RegistryCertificates})
		if err != nil {
			return nil, err
		}

		ctx = roots.With(ctx, trusted)
	}

	if v.DockerConfig == nil {
		return ctx, nil
	}

	contents, err := v.DockerConfig.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the Docker configuration: %w", err)
	}

	logins, err := login.Parse(contents)
	if err != nil {
		return nil, err
	}

	return login.With(ctx, logins), nil
}

// signaturesRun returns the receipt of Signatures, which reads what files
// declares, however it ended.
func (v *CosignValidate) signaturesRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files,
) *sarif.Run {
	verifies := newVerifier()

	return receipt(ctx, "cosign-validate signatures", func(run *sarif.Run) error {
		loggedIn, err := v.loggedIn(ctx)
		if err != nil {
			return err
		}

		src, err := directory.Resolved(loggedIn, ws, files)
		if err != nil {
			return err
		}

		rules, err := rulesOf(loggedIn, src)
		if err != nil {
			return err
		}

		marked, err := khrespins.Marked(loggedIn, treedirectory.Tree{Directory: src})
		if err != nil {
			return err
		}

		pinned, pinFindings, err := verifies.pins(loggedIn, rules, marked)
		if err != nil {
			return err
		}

		unkept, err := idles(rules, marked, func(file string) (string, error) {
			return src.File(file).Contents(loggedIn)
		})
		if err != nil {
			return err
		}

		nodes, nodeFindings, err := verifies.nodes(loggedIn, src)
		if err != nil {
			return err
		}

		for _, p := range pinned {
			outcome.Reported(run, p.kind, p.uri)
		}

		for _, n := range nodes {
			outcome.Reported(run, outcome.KindFile, n.file)
		}

		judge(run, slices.Concat(pinFindings, nodeFindings))
		note(run, pinned, nodes, unkept)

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
// default is not among them. One that is no image reference is an error, since no
// rule can be said to govern it. It returns the nodes, and what node finds in
// each.
func (v *verifier) nodes(
	ctx context.Context, src *dagger.Directory,
) (examined []node, found []finding, err error) {
	files, err := fleet.AllRenderedFiles(ctx, src)
	if err != nil {
		return nil, nil, err
	}

	for _, file := range files {
		contents, readErr := src.File(file).Contents(ctx)
		if readErr != nil {
			return nil, nil, fmt.Errorf("read %s: %w", file, readErr)
		}

		n, more, nodeErr := v.node(ctx, file, contents)
		if nodeErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", file, nodeErr)
		}

		examined, found = append(examined, n), append(found, more...)
	}

	return examined, found, nil
}

// A node is a rendered Talos node's configuration, and what its policy demands.
type node struct {
	// file is the configuration's path.
	file string
	// images is how many images it names, and held how many of them a rule
	// holds to a signature.
	images, held int
}

// node verifies the images of contents, the configuration of the node rendered
// at file, as nodes says. It finds each image a rule rejects, and a node that
// names images and has no rule for any, at the node.
func (v *verifier) node(
	ctx context.Context, file, contents string,
) (n node, found []finding, err error) {
	n.file = file

	rules, err := policy.Parse(contents)
	if err != nil {
		return n, nil, err
	}

	images, err := fleet.Images(contents)
	if err != nil {
		return n, nil, err
	}

	n.images = len(images)
	if len(images) > 0 && len(rules) == 0 {
		return n, []finding{{file, ruleNoPolicy, noPolicy(len(images))}}, nil
	}

	for _, image := range images {
		if malformed := policy.WellFormed(image); malformed != nil {
			return n, nil, malformed
		}

		r, ok := policy.Match(rules, image)
		if !ok {
			continue
		}

		if !r.Skip && !r.Deny {
			n.held++
		}

		var rejected error
		if verifyErr := v.image(ctx, r, image); verifyErr != nil {
			rejected = fmt.Errorf("%s: %w", image, verifyErr)
		}

		more, sortErr := sorted(file, ruleRejects, rejected)
		if sortErr != nil {
			return n, nil, sortErr
		}

		found = append(found, more...)
	}

	return n, found, nil
}

// noPolicy says that a node naming images has no policy for them.
func noPolicy(images int) string {
	return fmt.Sprintf("no %s rule, so nothing demands a signature of what it pulls (images: %d): "+
		"add a rule naming each signer, or one for image \"*\" that skips it, with a comment "+
		"saying why", policy.Kind, images)
}

// applyRule applies rule r to image, as a Talos node does; see talos.go.
func applyRule(
	ctx context.Context, r policy.Rule, image string, trusted func() (root.TrustedMaterial, error),
) error {
	switch {
	case r.Deny:
		return fmt.Errorf("denied by the rule for %s", r.Image)
	case r.Skip:
		return nil
	}

	co, err := checkOptsFromRule(r, trusted)
	if err != nil {
		return fmt.Errorf("the rule for %s: %w", r.Image, err)
	}

	if _, err := verifyImage(ctx, image, co); err != nil {
		return fmt.Errorf("the rule for %s: %w", r.Image, err)
	}

	return nil
}
