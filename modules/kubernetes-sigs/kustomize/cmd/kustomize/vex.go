// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"

	"github.com/google/go-containerregistry/pkg/name"
	packageurl "github.com/package-url/packageurl-go"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"

	"dagger/kustomize/internal/dagger"
	"dagger/kustomize/internal/dagger/clients/cosign"
	"dagger/kustomize/internal/dagger/clients/govulncheck"
)

// VEX returns an OpenVEX document of the function's binary as it ships in the
// image at ref, such as ghcr.io/org/fn@sha256:...: govulncheck's statements of
// whether each known vulnerability of a module the binary includes is
// reachable in it. Each statement names the image, as a pkg:oci purl, and the
// author is the image's repository: whoever publishes there makes the
// statements, and signs them.
func (f *KrmFunction) VEX(
	ctx context.Context,
	// The image the binary ships in, by digest.
	ref string,
) (*dagger.File, error) {
	purl, err := ociPURL(ref)
	if err != nil {
		return nil, err
	}

	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	digest, err := name.NewDigest(ref)
	if err != nil {
		return nil, fmt.Errorf("%q is not an image by digest: %w", ref, err)
	}

	return binaryVEX(ctx, bin, purl, digest.Context().Name())
}

// binaryVEX returns an OpenVEX document of binary, a Go executable, as product
// ships it: govulncheck's statement of whether each known vulnerability of a
// module the binary includes is reachable in it. A vulnerability whose code the
// binary includes but never calls is not_affected,
// vulnerable_code_not_in_execute_path, which a scanner that reads only an
// SBOM's versions cannot tell. govulncheck reads the binary itself and names
// its product as unknown, so each statement names product instead, and the
// document names author as the one who makes the statements.
func binaryVEX(
	ctx context.Context, binary *dagger.File, product, author string,
) (*dagger.File, error) {
	const (
		bin = "/binary"
		// mode is how govulncheck scans a compiled executable.
		mode = "binary"
	)

	out, err := govulncheck.New().Ctr().
		WithMountedFile(bin, binary).
		WithExec([]string{"-mode", mode, "-format", "openvex", bin},
			dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("govulncheck: %w", err)
	}

	doc, err := vex.WithProduct([]byte(out), product, author)
	if err != nil {
		return nil, err
	}

	return core.NewDirectory().WithNewFile("vex.json", string(doc)).File("vex.json"), nil
}

// ociPURL returns the package URL of the image at ref, repository@digest, as
// the purl spec writes an OCI image: pkg:oci/<name>@<digest>?repository_url=<repository>.
func ociPURL(ref string) (string, error) {
	digest, err := name.NewDigest(ref)
	if err != nil {
		return "", fmt.Errorf("%q is not an image by digest: %w", ref, err)
	}

	repo := digest.Context()
	qualifiers := packageurl.QualifiersFromMap(map[string]string{"repository_url": repo.Name()})
	purl := packageurl.NewPackageURL(packageurl.TypeOCI, "", path.Base(repo.RepositoryStr()),
		digest.DigestStr(), qualifiers, "")

	return purl.ToString(), nil
}

// reattestVEX attests document, ref's OpenVEX as it is now, to ref, an image signed
// before, unless ref's newest attested VEX already states what document does. An
// image whose code is unchanged keeps its signature and its other
// attestations, but what its VEX states can change: a vulnerability becomes
// known, or a fix ships. Only then does it carry a new VEX.
func reattestVEX(
	ctx context.Context, ref string, document *dagger.File,
	signingKey, signingPassword, identityToken *dagger.Secret,
	registryUsername string, registryPassword *dagger.Secret,
) error {
	attested, err := cosign.New().Attestations(ctx, ref, "openvex", cosign.CosignAttestationsOpts{
		SigningKey:       signingKey,
		SigningPassword:  signingPassword,
		IdentityToken:    identityToken,
		RegistryUsername: registryUsername,
		RegistryPassword: registryPassword,
	})
	if err != nil {
		return err
	}

	fresh, err := document.Contents(ctx)
	if err != nil {
		return err
	}

	restated, err := vex.Restates(attested, []byte(fresh))
	if err != nil || restated {
		return err
	}

	return cosign.New().SignImage(ctx, ref, cosign.CosignSignImageOpts{
		Openvex:          document,
		SigningKey:       signingKey,
		SigningPassword:  signingPassword,
		IdentityToken:    identityToken,
		RegistryUsername: registryUsername,
		RegistryPassword: registryPassword,
		AttestOnly:       true,
	})
}
