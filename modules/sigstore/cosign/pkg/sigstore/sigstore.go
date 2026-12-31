// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package sigstore reads and verifies Sigstore bundles: who signed an artifact,
// keyless, from the bundle published beside it, as a GitHub release publishes one
// beside each asset.
//
// It finds the bundle under the suffixes projects use, and verifies that its
// signer is the one expected, or a GitHub Actions workflow of the project, run for
// the release's tag: a release the project's own CI signed.
//
// It is a Go package, not a Dagger module, so every module that reads a
// bundle shares one reading of it.
package sigstore

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

// BundleSuffixes are the file name suffixes projects give an artifact's Sigstore
// bundle, published beside it, in the order they are looked for: cosign's
// .sigstore.json, and the older .bundle.
var BundleSuffixes = []string{".sigstore.json", ".bundle"}

// GitHubActions is the OIDC issuer of a keyless signature made in GitHub
// Actions.
const GitHubActions = "https://token.actions.githubusercontent.com"

// Verify verifies that b signs the artifact with digest, sha256:<hex>, keyless as signer,
// against trusted: that a trusted authority issued the certificate, that a log has it and the
// signature, and that both are of this artifact.
func Verify(
	b *bundle.Bundle, trusted root.TrustedMaterial, digest string,
	signer *verify.CertificateIdentity,
) error {
	sum, err := hex.DecodeString(strings.TrimPrefix(digest, "sha256:"))
	if err != nil {
		return fmt.Errorf("digest %s: %w", digest, err)
	}

	verifier, err := verify.NewVerifier(trusted,
		verify.WithSignedCertificateTimestamps(1),
		verify.WithTransparencyLog(1),
		verify.WithObserverTimestamps(1))
	if err != nil {
		return fmt.Errorf("prepare the verifier: %w", err)
	}

	if _, err := verifier.Verify(b, verify.NewPolicy(
		verify.WithArtifactDigest("sha256", sum), verify.WithCertificateIdentity(*signer),
	)); err != nil {
		return fmt.Errorf("verify the bundle: %w", err)
	}

	return nil
}

// VerifyWorkflow verifies as Verify does that a GitHub Actions workflow of repo, owner/name,
// run for the tag, signed the artifact with digest: a release its own CI signed.
func VerifyWorkflow(
	b *bundle.Bundle, trusted root.TrustedMaterial, digest, repo, tag string,
) error {
	identity, issuer, err := Signer(b)
	if err != nil {
		return err
	}

	if !SignedByWorkflow(identity, issuer, repo, tag) {
		return fmt.Errorf("signed by %s from %s, not by a workflow of %s at %s",
			identity, issuer, repo, tag)
	}

	signer, err := verify.NewShortCertificateIdentity(issuer, "", identity, "")
	if err != nil {
		return fmt.Errorf("name the signer: %w", err)
	}

	return Verify(b, trusted, digest, &signer)
}

// SignedByWorkflow reports whether identity and issuer, a keyless signer as
// Signer returns it, are a GitHub Actions workflow of repo, owner/name, run for
// the tag. It compares names alone: VerifyWorkflow verifies the signature too.
func SignedByWorkflow(identity, issuer, repo, tag string) bool {
	workflow, ok := strings.CutSuffix(identity, "@refs/tags/"+tag)

	return ok && issuer == GitHubActions &&
		strings.HasPrefix(workflow, "https://github.com/"+repo+"/.github/workflows/")
}

// Parse returns the Sigstore bundle in contents.
func Parse(contents []byte) (*bundle.Bundle, error) {
	b := &bundle.Bundle{}
	if err := b.UnmarshalJSON(contents); err != nil {
		return nil, fmt.Errorf("read the bundle: %w", err)
	}

	return b, nil
}

// Signer returns the identity and OIDC issuer that the keyless certificate in b names,
// which anybody can write: only Verify says that they signed. It fails when b holds no
// certificate, as when it was signed with a key: a key names no identity to check.
func Signer(b *bundle.Bundle) (identity, issuer string, err error) {
	content, err := b.VerificationContent()
	if err != nil {
		return "", "", fmt.Errorf("read what verifies it: %w", err)
	}

	cert := content.Certificate()
	if cert == nil {
		return "", "", errors.New("it holds no certificate: it was signed with a key, not keyless")
	}

	summary, err := certificate.SummarizeCertificate(cert)
	if err != nil {
		return "", "", fmt.Errorf("read the certificate: %w", err)
	}

	if summary.Issuer == "" {
		return "", "", errors.New("its certificate names no OIDC issuer")
	}

	return summary.SubjectAlternativeName, summary.Issuer, nil
}
