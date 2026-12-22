// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/attestation"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/identity"

	"dagger/kustomize/internal/dagger"
	"dagger/kustomize/internal/dagger/clients/cosign"
)

const (
	// signingConfig is a cosign signing config with no services, so a signature
	// is made with the key alone and recorded in no transparency log.
	signingConfig = "/signing-config.json"
	// signingKeyFile is where the signing key is mounted.
	signingKeyFile = "/cosign.key"
	// publicKey is where signed writes the public half of a signing key.
	publicKey = "/cosign.pub"
	// registryPasswordVariable holds the registry password inside the
	// container, so it never appears in a command the engine records.
	registryPasswordVariable = "REGISTRY_PASSWORD"
	// passwordVariable is where cosign reads the signing key's password.
	passwordVariable = "COSIGN_PASSWORD"
	// openvexPredicate is where sign mounts an OpenVEX attestation.
	openvexPredicate = "/vex.json"
)

// The kinds of attestation sign attaches to a function's image, as cosign
// attest --type names them.
const (
	kindSPDX      = "spdxjson"
	kindCycloneDX = "cyclonedx"
	kindOpenVEX   = "openvex"
)

// attestationKinds are the attestations sign attaches to a function's image.
var attestationKinds = []string{kindSPDX, kindCycloneDX, kindOpenVEX}

// signer is who signs an image: with a cosign key, from cosign
// generate-key-pair, and its password, or keyless with an OIDC identity token;
// and, when given, the registry credentials to push the signature with.
type signer struct {
	key, password, token *dagger.Secret
	registryUsername     string
	registryPassword     *dagger.Secret
}

// attested is a document sign attaches as a signed attestation of kind, as
// cosign attest --type names it, mounted at predicate.
type attested struct {
	file            *dagger.File
	kind, predicate string
}

// valid fails unless s signs with exactly one of a key and a token, and gives
// its registry credentials together or not at all.
func (s signer) valid() error {
	if (s.key == nil) == (s.token == nil) {
		return errors.New("sign with a key or keyless: give one of signing-key and identity-token")
	}

	if (s.registryUsername == "") != (s.registryPassword == nil) {
		return errors.New("registry-username and registry-password go together")
	}

	return nil
}

// container returns cosign's container with s's registry password, and the
// flags that pass the credentials to cosign.
func (s signer) container() (ctr *dagger.Container, flags []string) {
	ctr = cosign.New().Ctr()
	if s.registryPassword == nil {
		return ctr, nil
	}

	return ctr.WithSecretVariable(registryPasswordVariable, s.registryPassword),
		[]string{
			"--registry-username", s.registryUsername,
			"--registry-password", `"$` + registryPasswordVariable + `"`,
		}
}

// withKey returns ctr with s's key mounted and its password, empty when it
// has none, where cosign reads it.
func (s signer) withKey(ctr *dagger.Container) *dagger.Container {
	ctr = ctr.WithMountedSecret(signingKeyFile, s.key)
	if s.password != nil {
		return ctr.WithSecretVariable(passwordVariable, s.password)
	}

	return ctr.WithEnvVariable(passwordVariable, "")
}

// sign signs ref, an image reference by digest, and attaches each of
// documents given as a signed attestation. With attestOnly it attaches them to
// an image signed before, and signs it no more.
//
// A key's signature is recorded in no transparency log, so verify it with the
// public key and --insecure-ignore-tlog. A keyless one is recorded in
// Sigstore's public log, with the certificate Fulcio issued for the token's
// identity, so verify it by that identity, with --certificate-identity and
// --certificate-oidc-issuer.
func (s signer) sign(ctx context.Context, ref string, documents []attested, attestOnly bool) error {
	if err := s.valid(); err != nil {
		return err
	}

	if _, err := name.NewDigest(ref); err != nil {
		return fmt.Errorf("%s is not an image reference by digest: %w", ref, err)
	}

	ctr, flags := s.container()
	if s.token != nil {
		// Keyless: Fulcio certifies the token's identity, and Rekor records the
		// signature, cosign's defaults. cosign reads the token from SIGSTORE_ID_TOKEN.
		ctr = ctr.WithSecretVariable("SIGSTORE_ID_TOKEN", s.token)
	} else {
		ctr = s.withKey(ctr).
			WithExec([]string{"signing-config", "create", "--out", signingConfig},
				dagger.ContainerWithExecOpts{UseEntrypoint: true})
		flags = append(flags, "--key", signingKeyFile, "--signing-config", signingConfig)
	}

	if !attestOnly {
		ctr = ctr.WithExec(cosignShell("sign --yes", flags, ref))
	}

	for _, d := range documents {
		if d.file == nil {
			continue
		}

		ctr = ctr.WithMountedFile(d.predicate, d.file).
			WithExec(cosignShell("attest --yes --type "+d.kind+" --predicate "+d.predicate,
				flags, ref))
	}

	if _, err := ctr.Sync(ctx); err != nil {
		return fmt.Errorf("sign %s: %w", ref, declaration.Explain(err))
	}

	return nil
}

// signed reports whether ref, an image reference by digest, already carries
// what sign would give it: a signature, and an attestation of each of kinds,
// each verifying as s made it. So a signer can skip an image it signed before,
// rather than sign it again.
//
// Anything that does not verify, for any reason, is false, so a caller that
// signs when it is false signs again rather than leave an image unsigned.
// Keyless, the identity is a GitHub Actions workflow's, from the token's
// job_workflow_ref and issuer; it is false for a token from anywhere else.
func (s signer) signed(ctx context.Context, ref string, kinds []string) (bool, error) {
	if _, err := name.NewDigest(ref); err != nil {
		return false, fmt.Errorf("%s is not an image reference by digest: %w", ref, err)
	}

	ctr, flags, ok, err := s.verifier(ctx)
	if err != nil || !ok {
		return false, err
	}

	ctr = ctr.WithExec(cosignShell("verify", flags, ref))
	for _, kind := range kinds {
		ctr = ctr.WithExec(cosignShell("verify-attestation --type "+kind, flags, ref))
	}

	if _, err = ctr.Sync(ctx); err != nil {
		if _, isExec := errors.AsType[*dagger.ExecError](err); isExec {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

// attestations returns the predicates of ref's attestations of kind, such as
// openvex, that verify as s made them, as signed verifies them: each
// predicate's JSON. It is empty when none verifies, for any reason, as signed
// is false.
func (s signer) attestations(ctx context.Context, ref, kind string) ([]string, error) {
	if _, err := name.NewDigest(ref); err != nil {
		return nil, fmt.Errorf("%s is not an image reference by digest: %w", ref, err)
	}

	ctr, flags, ok, err := s.verifier(ctx)
	if err != nil || !ok {
		return []string{}, err
	}

	out, err := ctr.WithExec(cosignShell("verify-attestation --type "+kind, flags, ref)).
		Stdout(ctx)
	if err != nil {
		if _, isExec := errors.AsType[*dagger.ExecError](err); isExec {
			return []string{}, nil
		}

		return nil, err
	}

	return attestation.Predicates(out)
}

// verifier returns the container and flags of cosign verify and
// verify-attestation for a signature s made. It is false for a token whose
// identity it cannot read, which nothing could verify as.
func (s signer) verifier(
	ctx context.Context,
) (ctr *dagger.Container, flags []string, ok bool, err error) {
	if invalid := s.valid(); invalid != nil {
		return nil, nil, false, invalid
	}

	ctr, flags = s.container()
	if s.token != nil {
		token, terr := s.token.Plaintext(ctx)
		if terr != nil {
			return nil, nil, false, terr
		}

		workflow, issuer, found := identity.Workflow(token)
		if !found {
			return nil, nil, false, nil
		}

		return ctr, append(flags, "--certificate-identity", workflow,
			"--certificate-oidc-issuer", issuer), true, nil
	}

	// sign records a key's signature in no transparency log.
	ctr = s.withKey(ctr).WithExec([]string{
		"public-key", "--key", signingKeyFile,
		"--outfile", publicKey,
	}, dagger.ContainerWithExecOpts{UseEntrypoint: true})

	return ctr, append(flags, "--key", publicKey, "--insecure-ignore-tlog"), true, nil
}

// cosignShell returns a cosign command, with flags and ref appended, to run in
// sh, so a flag may read a secret from the environment, "$REGISTRY_PASSWORD",
// inside the container and never in the command the engine records. The other
// words are flags, an image reference and paths, which need no quoting.
func cosignShell(command string, flags []string, ref string) []string {
	words := append(append([]string{"cosign", command}, flags...), ref)

	return []string{"sh", "-c", strings.Join(words, " ")}
}
