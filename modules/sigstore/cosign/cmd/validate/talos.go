// SPDX-License-Identifier: MPL-2.0

// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// This file ports the image signature verification of the pinned Talos Linux
// release, the files listed below its mark, from
// https://github.com/siderolabs/talos, so that this check accepts exactly the
// images a Talos node would. The verification order and every verification call
// are Talos's. Registry access goes through go-containerregistry instead of
// containerd, so Talos's tag-fetch fallback is left out: containerd's resolver
// resolves a tag with one request and fetches its manifest by digest with
// another, which a registry CDN such as registry.k8s.io can route to backends
// that disagree, while remote.Get fetches a tag's manifest in one request.
// An error Talos drops, or keeps only the last of, is joined to the one returned
// here, so that an image whose signature could not be read is told from one that
// has none; which images it accepts is unchanged.
// Like its source, the file is under the MPL-2.0.
// The modules it imports are held at the versions the pinned Talos release
// builds with. The mark names the Talos release the port was last compared
// with.
//
//talos:ports github.com/siderolabs/talos@v1.14.7
// internal/pkg/containers/image/verify/verify.go
// internal/pkg/containers/image/verify/internal/cosign/cosign.go

package main

import (
	"context"
	"crypto"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/sigstore/cosign/v3/pkg/cosign"
	"github.com/sigstore/cosign/v3/pkg/cosign/bundle"
	"github.com/sigstore/cosign/v3/pkg/oci"
	"github.com/sigstore/cosign/v3/pkg/oci/static"
	sgbundle "github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	sigsig "github.com/sigstore/sigstore/pkg/signature"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

const (
	maxBundleSize  = 1024 * 1024
	maxPayloadSize = 1024 * 1024
	maxLayers      = 100

	sigstoreBundleMediaTypePrefix = "application/vnd.dev.sigstore.bundle"
)

// checkOpts returns the cosign options for rule, as Talos's
// cosignCheckOptsFromRule does: a keyless rule verifies against Sigstore's
// trusted root and the rule's identity; a public key rule, offline, against the
// key.
func checkOpts(
	r policy.Rule, trusted func() (root.TrustedMaterial, error),
) (cosign.CheckOpts, error) {
	switch {
	case r.Keyless != nil:
		tm, err := trusted()
		if err != nil {
			return cosign.CheckOpts{}, fmt.Errorf("failed to get trusted root: %w", err)
		}

		return cosign.CheckOpts{
			TrustedMaterial: tm,
			Identities: []cosign.Identity{{
				Subject:       r.Keyless.Subject,
				SubjectRegExp: r.Keyless.SubjectRegex,
				Issuer:        r.Keyless.Issuer,
			}},
		}, nil
	case r.PublicKey != nil:
		pub, err := cryptoutils.UnmarshalPEMToPublicKey([]byte(r.PublicKey.Certificate))
		if err != nil {
			return cosign.CheckOpts{}, fmt.Errorf("failed to unmarshal public key: %w", err)
		}

		verifier, err := sigsig.LoadVerifier(pub, crypto.SHA256)
		if err != nil {
			return cosign.CheckOpts{}, fmt.Errorf("failed to load public key: %w", err)
		}

		return cosign.CheckOpts{Offline: true, IgnoreTlog: true, SigVerifier: verifier}, nil
	default:
		return cosign.CheckOpts{}, errors.New("unsupported verifier type in rule")
	}
}

// verifyImage verifies image as Talos's VerifyImage does, in its order:
//
//  1. OCI referrers that are Sigstore bundles; when there are any, one of them
//     must verify, and nothing else is tried.
//  2. The bundle tag, sha256-<digest>, for bundles stored as a tag.
//  3. The legacy signature tag, sha256-<digest>.sig.
func verifyImage(ctx context.Context, image string, co cosign.CheckOpts) (string, error) {
	ref, err := name.ParseReference(image)
	if err != nil {
		return "", fmt.Errorf("failed to parse image reference: %w", err)
	}

	opts := []remote.Option{remote.WithContext(ctx)}

	desc, err := remote.Head(ref, opts...)
	if err != nil {
		return "", fmt.Errorf("failed to resolve %s: %w", image, err)
	}

	imageDigest := desc.Digest
	repo := ref.Context()

	digestBytes, err := hex.DecodeString(imageDigest.Hex)
	if err != nil {
		return "", fmt.Errorf("failed to decode digest hex: %w", err)
	}

	artifactPolicyOption := verify.WithArtifactDigest(imageDigest.Algorithm, digestBytes)

	// Step 1: OCI referrers for new-style Sigstore bundles.
	bundleRefs, referrersErr := bundleReferrers(repo.Digest(imageDigest.String()), opts)
	if len(bundleRefs) > 0 {
		return verifyBundleReferrers(ctx, repo, bundleRefs, artifactPolicyOption, co, opts)
	}

	// Step 2: the bundle tag, for new-style bundles stored as a tag.
	verified, result, bundleErr := verifyFromBundleTag(
		ctx, repo, imageDigest, artifactPolicyOption, co, opts)
	if verified {
		if bundleErr != nil {
			return "", errors.Join(referrersErr, bundleErr)
		}

		return result, nil
	}

	// Step 3: the legacy .sig tag.
	result, legacyErr := verifyFromLegacySigTag(ctx, repo, imageDigest, co, opts)
	if legacyErr != nil {
		return "", fmt.Errorf("no valid signature found: %w",
			errors.Join(referrersErr, bundleErr, legacyErr))
	}

	return result, nil
}

// bundleReferrers returns the referrers of image that are Sigstore bundles.
func bundleReferrers(image name.Digest, opts []remote.Option) ([]ggcrv1.Descriptor, error) {
	index, err := remote.Referrers(image, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to list referrers: %w", err)
	}

	manifest, err := index.IndexManifest()
	if err != nil {
		return nil, fmt.Errorf("failed to list referrers: %w", err)
	}

	var bundleRefs []ggcrv1.Descriptor

	for i := range manifest.Manifests {
		r := manifest.Manifests[i]
		if strings.HasPrefix(r.ArtifactType, sigstoreBundleMediaTypePrefix) {
			bundleRefs = append(bundleRefs, r)
		}
	}

	return bundleRefs, nil
}

func verifyBundleReferrers(
	ctx context.Context, repo name.Repository, referrers []ggcrv1.Descriptor,
	artifactPolicyOption verify.ArtifactPolicyOption, co cosign.CheckOpts, opts []remote.Option,
) (string, error) {
	var failed error

	for _, referrer := range referrers {
		b, err := fetchBundleFromReferrer(repo, referrer, opts)
		if err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		co.NewBundleFormat = true

		if _, err := cosign.VerifyNewBundle(ctx, &co, artifactPolicyOption, b); err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		return "verified via bundle referrer with digest " + referrer.Digest.String(), nil
	}

	if failed != nil {
		return "", fmt.Errorf("no valid bundle referrer: %w", failed)
	}

	return "", errors.New("no valid bundle referrers")
}

func verifyFromBundleTag(
	ctx context.Context, repo name.Repository, imageDigest ggcrv1.Hash,
	artifactPolicyOption verify.ArtifactPolicyOption, co cosign.CheckOpts, opts []remote.Option,
) (bool, string, error) {
	bundleTag := strings.ReplaceAll(imageDigest.String(), ":", "-")

	desc, err := remote.Get(repo.Tag(bundleTag), opts...)
	if err != nil {
		var terr *transport.Error
		if errors.As(err, &terr) && terr.StatusCode == http.StatusNotFound {
			return false, "", errors.New("bundle tag not found")
		}

		return false, "", fmt.Errorf("failed to resolve bundle tag %s: %w", bundleTag, err)
	}

	var (
		bundleLayers []ggcrv1.Descriptor
		skipped      error
	)

	switch desc.MediaType {
	case types.OCIManifestSchema1:
		img, ierr := desc.Image()
		if ierr != nil {
			return false, "", fmt.Errorf("failed to fetch bundle manifest: %w", ierr)
		}

		manifest, merr := img.Manifest()
		if merr != nil {
			return false, "", fmt.Errorf("failed to fetch bundle manifest: %w", merr)
		}

		bundleLayers = bundleLayersOf(manifest)
	case types.OCIImageIndex:
		idx, ierr := desc.ImageIndex()
		if ierr != nil {
			return false, "", fmt.Errorf("failed to fetch bundle index: %w", ierr)
		}

		if bundleLayers, skipped, err = indexedLayers(idx); err != nil {
			return false, "", err
		}
	default:
		return false, "", nil
	}

	if len(bundleLayers) == 0 {
		return false, "", skipped
	}

	result, err := verifyBundleLayers(ctx, repo, bundleLayers, artifactPolicyOption, co, opts)
	if err != nil {
		err = errors.Join(skipped, err)
	}

	return true, result, err
}

// indexedLayers returns the bundle layers of the images idx lists, and why it
// could not read those it skipped.
func indexedLayers(idx ggcrv1.ImageIndex) (layers []ggcrv1.Descriptor, skipped, err error) {
	index, err := idx.IndexManifest()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch bundle index: %w", err)
	}

	for _, m := range index.Manifests[:min(maxLayers, len(index.Manifests))] {
		if m.MediaType != types.OCIManifestSchema1 {
			continue
		}

		img, err := idx.Image(m.Digest)
		if err != nil {
			skipped = errors.Join(skipped, err)

			continue
		}

		manifest, err := img.Manifest()
		if err != nil {
			skipped = errors.Join(skipped, err)

			continue
		}

		layers = append(layers, bundleLayersOf(manifest)...)
	}

	return layers, skipped, nil
}

func bundleLayersOf(manifest *ggcrv1.Manifest) []ggcrv1.Descriptor {
	var layers []ggcrv1.Descriptor

	for _, layer := range manifest.Layers[:min(maxLayers, len(manifest.Layers))] {
		if strings.HasPrefix(string(layer.MediaType), sigstoreBundleMediaTypePrefix) {
			layers = append(layers, layer)
		}
	}

	return layers
}

func verifyFromLegacySigTag(
	ctx context.Context, repo name.Repository, imageDigest ggcrv1.Hash,
	co cosign.CheckOpts, opts []remote.Option,
) (string, error) {
	signatureTag := strings.ReplaceAll(imageDigest.String(), ":", "-") + ".sig"

	desc, err := remote.Get(repo.Tag(signatureTag), opts...)
	if err != nil {
		var terr *transport.Error
		if errors.As(err, &terr) && terr.StatusCode == http.StatusNotFound {
			return "", errors.New("legacy signature tag not found")
		}

		return "", fmt.Errorf("failed to resolve .sig tag %s: %w", signatureTag, err)
	}

	if desc.MediaType != types.OCIManifestSchema1 {
		return "", fmt.Errorf("unexpected media type for .sig manifest: %s", desc.MediaType)
	}

	img, err := desc.Image()
	if err != nil {
		return "", fmt.Errorf("failed to fetch .sig manifest: %w", err)
	}

	manifest, err := img.Manifest()
	if err != nil {
		return "", fmt.Errorf("failed to fetch .sig manifest: %w", err)
	}

	layers := manifest.Layers[:min(maxLayers, len(manifest.Layers))]

	return verifyLegacyLayers(ctx, repo, layers, imageDigest, co, opts)
}

func verifyBundleLayers(
	ctx context.Context, repo name.Repository, layers []ggcrv1.Descriptor,
	artifactPolicyOption verify.ArtifactPolicyOption, co cosign.CheckOpts, opts []remote.Option,
) (string, error) {
	var failed error

	for _, layer := range layers {
		b, err := fetchBundleFromLayer(repo, layer, opts)
		if err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		co.NewBundleFormat = true

		if _, err := cosign.VerifyNewBundle(ctx, &co, artifactPolicyOption, b); err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		return "verified via bundle", nil
	}

	if failed != nil {
		return "", fmt.Errorf("no valid bundle layer: %w", failed)
	}

	return "", errors.New("no valid bundle layers")
}

func verifyLegacyLayers(
	ctx context.Context, repo name.Repository, layers []ggcrv1.Descriptor, imageDigest ggcrv1.Hash,
	co cosign.CheckOpts, opts []remote.Option,
) (string, error) {
	var failed error

	for _, layer := range layers {
		sig, err := buildLegacySignature(repo, layer, opts)
		if err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		co.NewBundleFormat = false
		// verify that the signed payload references the image digest being verified
		co.ClaimVerifier = cosign.SimpleClaimVerifier

		bundleVerified, err := cosign.VerifyImageSignature(ctx, sig, imageDigest, &co)
		if err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		return fmt.Sprintf("verified via legacy signature (bundle verified %v)", bundleVerified), nil
	}

	if failed != nil {
		return "", fmt.Errorf("no valid legacy signature: %w", failed)
	}

	return "", errors.New("no legacy signatures found")
}

func fetchBundleFromReferrer(
	repo name.Repository, referrer ggcrv1.Descriptor, opts []remote.Option,
) (*sgbundle.Bundle, error) {
	img, err := remote.Image(repo.Digest(referrer.Digest.String()), opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch bundle manifest: %w", err)
	}

	manifest, err := img.Manifest()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch bundle manifest: %w", err)
	}

	if len(manifest.Layers) != 1 {
		return nil, fmt.Errorf("expected exactly one layer in bundle manifest, got %d",
			len(manifest.Layers))
	}

	return fetchBundleFromLayer(repo, manifest.Layers[0], opts)
}

func fetchBundleFromLayer(
	repo name.Repository, layer ggcrv1.Descriptor, opts []remote.Option,
) (*sgbundle.Bundle, error) {
	bundleBytes, err := fetchBlob(repo, layer, maxBundleSize, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch bundle layer: %w", err)
	}

	b := &sgbundle.Bundle{}
	if err := b.UnmarshalJSON(bundleBytes); err != nil {
		return nil, fmt.Errorf("failed to parse sigstore bundle: %w", err)
	}

	if !b.MinVersion("v0.3") {
		return nil, errors.New("bundle version too old (requires v0.3+)")
	}

	return b, nil
}

func buildLegacySignature(
	repo name.Repository, layer ggcrv1.Descriptor, opts []remote.Option,
) (oci.Signature, error) {
	// The simple signing payload: what was signed.
	payload, err := fetchBlob(repo, layer, maxPayloadSize, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch signature layer: %w", err)
	}

	// The base64-encoded signature, from the layer's annotation.
	b64sig, ok := layer.Annotations[static.SignatureAnnotationKey]
	if !ok {
		return nil, errors.New("missing signature annotation")
	}

	var staticOpts []static.Option

	// The certificate and chain, for keyless (Fulcio-issued) signing.
	if certPEM, ok := layer.Annotations[static.CertificateAnnotationKey]; ok {
		chainPEM := layer.Annotations[static.ChainAnnotationKey]

		staticOpts = append(staticOpts, static.WithCertChain([]byte(certPEM), []byte(chainPEM)))
	}

	// The Rekor transparency log bundle, when there is one.
	if bundleJSON, ok := layer.Annotations[static.BundleAnnotationKey]; ok {
		var rb bundle.RekorBundle
		if err := json.Unmarshal([]byte(bundleJSON), &rb); err != nil {
			return nil, fmt.Errorf("failed to parse Rekor bundle annotation: %w", err)
		}

		staticOpts = append(staticOpts, static.WithBundle(&rb))
	}

	return static.NewSignature(payload, b64sig, staticOpts...)
}

// fetchBlob returns the content of blob layer of repo, up to limit bytes.
func fetchBlob(
	repo name.Repository, layer ggcrv1.Descriptor, limit int64, opts []remote.Option,
) ([]byte, error) {
	l, err := remote.Layer(repo.Digest(layer.Digest.String()), opts...)
	if err != nil {
		return nil, err
	}

	rc, err := l.Compressed()
	if err != nil {
		return nil, err
	}

	defer rc.Close() //nolint:errcheck // a read-only body: a close error changes nothing

	return io.ReadAll(io.LimitReader(rc, limit))
}
