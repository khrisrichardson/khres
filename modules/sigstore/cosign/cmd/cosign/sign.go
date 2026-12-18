// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/cosign/internal/dagger"
)

const (
	// signingConfig is a cosign signing config with no services, so a signature
	// is made with the key alone and recorded in no transparency log.
	signingConfig = "/signing-config.json"
	// verbCreate is the signing-config subcommand that writes one.
	verbCreate = "create"
	// spdxPredicate, cyclonedxPredicate and openvexPredicate are where
	// SignImage mounts the attestations it attaches.
	spdxPredicate      = "/sbom.spdx.json"
	cyclonedxPredicate = "/bom.cdx.json"
	openvexPredicate   = "/vex.json"
)

// SignImage signs ref, an image reference by digest, with a cosign key, or
// keyless with an OIDC identity token, and attaches spdx, cyclonedx and
// openvex, when given, as signed SPDX, CycloneDX and OpenVEX attestations.
// With attestOnly it attaches them to an image signed before, and signs it no
// more. It authenticates to the registry when given credentials.
//
// A key's signature is recorded in no transparency log, so verify it with the
// public key and --insecure-ignore-tlog. A keyless one is recorded in
// Sigstore's public log, with the certificate Fulcio issued for the token's
// identity, so verify it by that identity, with --certificate-identity and
// --certificate-oidc-issuer.
func (m *Cosign) SignImage(
	ctx context.Context,
	// The image reference, by digest, since a tag can move.
	ref string,
	// An SPDX JSON software bill of materials of the image to attest.
	// +optional
	spdx *dagger.File,
	// A CycloneDX JSON bill of materials of the image to attest, such as a
	// cryptography bill of materials.
	// +optional
	cyclonedx *dagger.File,
	// An OpenVEX document of the image to attest.
	// +optional
	openvex *dagger.File,
	// A cosign private key, from cosign generate-key-pair, to sign with.
	// +optional
	signingKey *dagger.Secret,
	// The password of the signing key.
	// +optional
	signingPassword *dagger.Secret,
	// An OIDC identity token to sign keyless with, such as GitHub Actions issues
	// for the sigstore audience.
	// +optional
	identityToken *dagger.Secret,
	// The user to sign as in the registry.
	// +optional
	registryUsername string,
	// The password or token of registryUsername.
	// +optional
	registryPassword *dagger.Secret,
	// Attach the attestations only, to an image signed before, with no new
	// signature.
	// +optional
	attestOnly bool,
) error {
	if (signingKey == nil) == (identityToken == nil) {
		return errors.New("sign with a key or keyless: give one of signing-key and identity-token")
	}

	if (registryUsername == "") != (registryPassword == nil) {
		return errors.New("registry-username and registry-password go together")
	}

	if _, err := name.NewDigest(ref); err != nil {
		return fmt.Errorf("%s is not an image reference by digest: %w", ref, err)
	}

	signer := m.Ctr

	var flags []string

	if registryPassword != nil {
		signer = signer.WithSecretVariable("REGISTRY_PASSWORD", registryPassword)

		flags = append(flags, "--registry-username", registryUsername,
			"--registry-password", `"$REGISTRY_PASSWORD"`)
	}

	if identityToken != nil {
		// Keyless: Fulcio certifies the token's identity, and Rekor records the
		// signature, cosign's defaults. cosign reads the token from SIGSTORE_ID_TOKEN.
		signer = signer.WithSecretVariable("SIGSTORE_ID_TOKEN", identityToken)
	} else {
		signer = signer.WithMountedSecret("/cosign.key", signingKey)
		if signingPassword != nil {
			signer = signer.WithSecretVariable("COSIGN_PASSWORD", signingPassword)
		} else {
			signer = signer.WithEnvVariable("COSIGN_PASSWORD", "")
		}

		signer = signer.WithExec([]string{"signing-config", verbCreate, "--out", signingConfig},
			dagger.ContainerWithExecOpts{UseEntrypoint: true})
		flags = append(flags, "--key", "/cosign.key", "--signing-config", signingConfig)
	}

	if !attestOnly {
		signer = signer.WithExec(shell("sign --yes", flags, ref))
	}

	for _, a := range []struct {
		file            *dagger.File
		kind, predicate string
	}{
		{spdx, "spdxjson", spdxPredicate},
		{cyclonedx, "cyclonedx", cyclonedxPredicate},
		{openvex, "openvex", openvexPredicate},
	} {
		if a.file == nil {
			continue
		}

		signer = signer.WithMountedFile(a.predicate, a.file).
			WithExec(shell("attest --yes --type "+a.kind+" --predicate "+a.predicate, flags, ref))
	}

	if _, err := signer.Sync(ctx); err != nil {
		return fmt.Errorf("sign %s: %w", ref, declaration.Explain(err))
	}

	return nil
}

// shell returns a cosign command, with flags and ref appended, to run in sh, so
// a flag may read a secret from the environment, "$REGISTRY_PASSWORD", inside
// the container and never in the command the engine records. The other words
// are flags, an image reference and paths, which need no quoting.
func shell(command string, flags []string, ref string) []string {
	words := append(append([]string{bin, command}, flags...), ref)

	return []string{"sh", "-c", strings.Join(words, " ")}
}
