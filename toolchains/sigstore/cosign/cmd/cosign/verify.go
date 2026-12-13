// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"

	"dagger/cosign/internal/dagger"
)

const (
	// publicKey is where Signed writes the public half of a signing key.
	publicKey = "/cosign.pub"
	// githubServer is what Fulcio puts before a GitHub Actions token's
	// job_workflow_ref to name the workflow a certificate is issued to.
	githubServer = "https://github.com/"
)

// Signed reports whether ref, an image reference by digest, already carries
// what SignImage would give it: a signature, and an attestation of each of
// attestations, such as spdxjson, cyclonedx and openvex, each verifying as
// made with signingKey, or keyless with the identity identityToken certifies.
// So a signer can skip an image it signed before, rather than sign it again.
//
// Anything that does not verify, for any reason, is false, so a caller that
// signs when it is false signs again rather than leave an image unsigned.
// Keyless, the identity is a GitHub Actions workflow's, from the token's
// job_workflow_ref and issuer; it is false for a token from anywhere else.
func (m *Cosign) Signed(
	ctx context.Context,
	// The image reference, by digest.
	ref string,
	// The attestation types SignImage attached, as cosign attest --type names them.
	// +optional
	attestations []string,
	// The cosign private key, from cosign generate-key-pair, SignImage signed with.
	// +optional
	signingKey *dagger.Secret,
	// The password of the signing key.
	// +optional
	signingPassword *dagger.Secret,
	// The OIDC identity token SignImage signed keyless with.
	// +optional
	identityToken *dagger.Secret,
	// The user to read the registry as.
	// +optional
	registryUsername string,
	// The password or token of registryUsername.
	// +optional
	registryPassword *dagger.Secret,
) (bool, error) {
	if _, err := name.NewDigest(ref); err != nil {
		return false, fmt.Errorf("%s is not an image reference by digest: %w", ref, err)
	}

	verifier, flags, ok, err := m.verifier(ctx, signingKey, signingPassword, identityToken,
		registryUsername, registryPassword)
	if err != nil || !ok {
		return false, err
	}

	verifier = verifier.WithExec(shell("verify", flags, ref))
	for _, kind := range attestations {
		verifier = verifier.WithExec(shell("verify-attestation --type "+kind, flags, ref))
	}

	if _, err = verifier.Sync(ctx); err != nil {
		if _, isExec := errors.AsType[*dagger.ExecError](err); isExec {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

// Attestations returns the predicates of ref's attestations of kind, such as
// openvex, that verify as made with signingKey, or keyless with the identity
// identityToken certifies, as Signed verifies them: each predicate's JSON. It
// is empty when none verifies, for any reason, as Signed is false.
func (m *Cosign) Attestations(
	ctx context.Context,
	// The image reference, by digest.
	ref string,
	// The attestation type, as cosign attest --type names it.
	kind string,
	// The cosign private key, from cosign generate-key-pair, SignImage signed with.
	// +optional
	signingKey *dagger.Secret,
	// The password of the signing key.
	// +optional
	signingPassword *dagger.Secret,
	// The OIDC identity token SignImage signed keyless with.
	// +optional
	identityToken *dagger.Secret,
	// The user to read the registry as.
	// +optional
	registryUsername string,
	// The password or token of registryUsername.
	// +optional
	registryPassword *dagger.Secret,
) ([]string, error) {
	if _, err := name.NewDigest(ref); err != nil {
		return nil, fmt.Errorf("%s is not an image reference by digest: %w", ref, err)
	}

	verifier, flags, ok, err := m.verifier(ctx, signingKey, signingPassword, identityToken,
		registryUsername, registryPassword)
	if err != nil || !ok {
		return []string{}, err
	}

	out, err := verifier.WithExec(shell("verify-attestation --type "+kind, flags, ref)).Stdout(ctx)
	if err != nil {
		if _, isExec := errors.AsType[*dagger.ExecError](err); isExec {
			return []string{}, nil
		}

		return nil, err
	}

	return predicates(out)
}

// predicates returns the predicate of each in-toto statement of out, the
// envelopes cosign verify-attestation writes, one JSON object to a line.
func predicates(out string) ([]string, error) {
	preds := []string{}

	for line := range strings.Lines(out) {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var envelope struct {
			Payload string `json:"payload"`
		}
		if err := json.Unmarshal([]byte(line), &envelope); err != nil {
			return nil, fmt.Errorf("read an attestation envelope: %w", err)
		}

		payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
		if err != nil {
			return nil, fmt.Errorf("decode an attestation payload: %w", err)
		}

		var statement struct {
			Predicate json.RawMessage `json:"predicate"`
		}
		if err := json.Unmarshal(payload, &statement); err != nil {
			return nil, fmt.Errorf("read an in-toto statement: %w", err)
		}

		preds = append(preds, string(statement.Predicate))
	}

	return preds, nil
}

// verifier returns the container and flags of cosign verify and
// verify-attestation for a signature made with signingKey, or keyless with
// the identity identityToken certifies. It is false for a token whose identity
// it cannot read, which nothing could verify as.
func (m *Cosign) verifier(
	ctx context.Context, signingKey, signingPassword, identityToken *dagger.Secret,
	registryUsername string, registryPassword *dagger.Secret,
) (verifier *dagger.Container, flags []string, ok bool, err error) {
	if (signingKey == nil) == (identityToken == nil) {
		return nil, nil, false, errors.New(
			"verify a key's or a keyless signature: give one of signing-key and identity-token")
	}

	if (registryUsername == "") != (registryPassword == nil) {
		return nil, nil, false, errors.New("registry-username and registry-password go together")
	}

	verifier = m.Ctr
	if registryPassword != nil {
		verifier = verifier.WithSecretVariable("REGISTRY_PASSWORD", registryPassword)

		flags = append(flags, "--registry-username", registryUsername,
			"--registry-password", `"$REGISTRY_PASSWORD"`)
	}

	if identityToken != nil {
		token, terr := identityToken.Plaintext(ctx)
		if terr != nil {
			return nil, nil, false, terr
		}

		identity, issuer, found := workflowIdentity(token)
		if !found {
			return nil, nil, false, nil
		}

		return verifier, append(flags, "--certificate-identity", identity,
			"--certificate-oidc-issuer", issuer), true, nil
	}

	verifier = verifier.WithMountedSecret("/cosign.key", signingKey)
	if signingPassword != nil {
		verifier = verifier.WithSecretVariable("COSIGN_PASSWORD", signingPassword)
	} else {
		verifier = verifier.WithEnvVariable("COSIGN_PASSWORD", "")
	}
	// SignImage records a key's signature in no transparency log.
	verifier = verifier.WithExec([]string{
		"public-key", "--key", "/cosign.key",
		"--outfile", publicKey,
	}, dagger.ContainerWithExecOpts{UseEntrypoint: true})

	return verifier, append(flags, "--key", publicKey, "--insecure-ignore-tlog"), true, nil
}

// workflowIdentity returns the identity and issuer Fulcio certifies for a
// GitHub Actions OIDC token: the workflow of its job_workflow_ref, on GitHub,
// and its iss. It is false for a token with no job_workflow_ref. The token is
// read, not verified: it is the caller's own, and only names what to look for.
func workflowIdentity(token string) (identity, issuer string, ok bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", "", false
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", false
	}

	var claims struct {
		Issuer      string `json:"iss"`
		WorkflowRef string `json:"job_workflow_ref"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Issuer == "" || claims.WorkflowRef == "" {
		return "", "", false
	}

	return githubServer + claims.WorkflowRef, claims.Issuer, true
}
