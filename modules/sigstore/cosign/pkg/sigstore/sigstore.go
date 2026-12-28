// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package sigstore reads Sigstore bundles: who signed an artifact, keyless,
// from the bundle published beside it, as a GitHub release publishes one beside
// each asset.
//
// It finds the bundle under the suffixes projects use, and says whether its
// signer is a GitHub Actions workflow of the project, run for the release's
// tag: a release the project's own CI signed.
//
// It is a Go package, not a Dagger module, so every module that reads a
// bundle shares one reading of it.
package sigstore

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
)

// BundleSuffixes are the file name suffixes projects give an artifact's Sigstore
// bundle, published beside it, in the order they are looked for: cosign's
// .sigstore.json, and the older .bundle.
var BundleSuffixes = []string{".sigstore.json", ".bundle"}

// GitHubActions is the OIDC issuer of a keyless signature made in GitHub
// Actions.
const GitHubActions = "https://token.actions.githubusercontent.com"

// SignedByWorkflow reports whether identity and issuer, a keyless signer as
// Signer returns it, are a GitHub Actions workflow of repo, owner/name, run for
// the tag: a release its own CI signed.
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

// Signer returns the identity and OIDC issuer of the keyless certificate in b. It
// fails when b holds no certificate, as when it was signed with a key: a key names
// no identity to check.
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
