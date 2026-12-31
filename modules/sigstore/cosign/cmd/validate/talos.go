// SPDX-License-Identifier: MPL-2.0

// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// This file ports the image signature verification of the pinned Talos Linux
// release, the files listed below its mark, from
// https://github.com/siderolabs/talos, so that this check accepts exactly the
// images a Talos node would. The verification order and every verification call
// are Talos's. The mark names the Talos release the port was last compared
// with. The rules, and how an image is matched to one, are in the policy
// package, which follows the last two files.
//
// It differs from Talos in how it reads a registry, through
// go-containerregistry instead of containerd:
//
//   - Talos's tag-fetch fallback is left out: containerd's resolver resolves a
//     tag with one request and fetches its manifest by digest with another,
//     which a registry CDN such as registry.k8s.io can route to backends that
//     disagree, while remote.Get fetches a tag's manifest in one request.
//   - A registry is read directly, with the login and the root certificate this
//     module was given for it, if any, not through a node's mirrors and
//     credentials. One on this host or a private address may be read by plain
//     HTTP, but not when the module was given a login or a root for it.
//   - A registry that fails to list referrers is not asked for the tag that
//     lists them in place of the API, as containerd asks for it. Step 2 reads
//     that same tag.
//   - The referrers are filtered by type once listed, where containerd also asks
//     the registry to filter them.
//
// It refuses what Talos may accept in three places, each a registry whose
// answers disagree or an image nobody could pull:
//
//   - An image that does not exist is refused, though its signature does.
//   - A manifest, bundle or payload whose content is not that of its digest is
//     refused.
//   - A manifest longer than the part Talos reads is refused, even when only
//     white space is beyond it.
//
// A keyless signature is verified against the trusted root Sigstore publishes
// now, where a node uses the copy it last fetched.
//
// An error Talos drops, or keeps only the last of, is joined to the one returned
// here, so that an image whose signature could not be read is told from one that
// has none; which images it accepts is unchanged.
//
// Like its source, the file is under the MPL-2.0.
// The modules it imports are held at the versions the pinned Talos release
// builds with.
//
//talos:ports github.com/siderolabs/talos@v1.15.0
// internal/pkg/containers/image/verify/verify.go
// internal/pkg/containers/image/verify/internal/cosign/cosign.go
// internal/pkg/containers/image/verify/internal/cosign/checkopts.go
// internal/pkg/containers/image/verify/internal/cosign/legacy.go
// internal/pkg/containers/image/verify/rules.go
// internal/pkg/containers/image/imageref/imageref.go

package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/types"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	rekorpb "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"
	sgbundle "github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"github.com/sigstore/sigstore-go/pkg/verify"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/sigstore/sigstore/pkg/signature/payload"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/login"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

const (
	// maxReferrersSize is the longest list of referrers containerd reads.
	maxReferrersSize = 4 * 1048 * 1048
	maxManifestSize  = 128 * 1024
	maxBundleSize    = 1024 * 1024
	maxPayloadSize   = 1024 * 1024
	maxLayers        = 100

	sigstoreBundleMediaTypePrefix = "application/vnd.dev.sigstore.bundle"
	sigstoreBundleV03ArtifactType = "application/vnd.dev.sigstore.bundle.v0.3+json"
)

// The annotations of a legacy cosign signature's layer.
const (
	signatureAnnotationKey   = "dev.cosignproject.cosign/signature"
	certificateAnnotationKey = "dev.sigstore.cosign/certificate"
	bundleAnnotationKey      = "dev.sigstore.cosign/bundle"
)

// checkOpts is how a signature is verified, as Talos's CheckOpts:
// keylessCheckOpts or publicKeyCheckOpts returns it.
type checkOpts struct {
	// Keyless: a Fulcio certificate, a Rekor transparency log entry and an SCT.
	trustedMaterial root.TrustedMaterial
	identity        verify.CertificateIdentity

	// A public key: no transparency log and no timestamps.
	publicKey signature.Verifier
}

// checkOptsFromRule returns the options for rule r: a keyless rule verifies
// against Sigstore's trusted root and the rule's identity; a public key rule,
// offline, against the key.
func checkOptsFromRule(
	r policy.Rule, trusted func() (root.TrustedMaterial, error),
) (checkOpts, error) {
	switch {
	case r.Keyless != nil:
		tm, err := trusted()
		if err != nil {
			return checkOpts{}, fmt.Errorf("failed to get trusted root: %w", err)
		}

		return keylessCheckOpts(tm, r.Keyless.Issuer, r.Keyless.Subject, r.Keyless.SubjectRegex)
	case r.PublicKey != nil:
		pub, err := cryptoutils.UnmarshalPEMToPublicKey([]byte(r.PublicKey.Certificate))
		if err != nil {
			return checkOpts{}, fmt.Errorf("failed to unmarshal public key: %w", err)
		}

		verifier, err := signature.LoadVerifier(pub, crypto.SHA256)
		if err != nil {
			return checkOpts{}, fmt.Errorf("failed to load public key: %w", err)
		}

		return publicKeyCheckOpts(verifier), nil
	default:
		return checkOpts{}, errors.New("unsupported verifier type in rule")
	}
}

// keylessCheckOpts returns the options for a keyless signature: its
// certificate must chain to a Fulcio CA of the trusted material, carry an SCT,
// be in the transparency log, and name the issuer, and the subject or one
// subjectRegex matches.
func keylessCheckOpts(
	trustedMaterial root.TrustedMaterial, issuer, subject, subjectRegex string,
) (checkOpts, error) {
	if trustedMaterial == nil {
		return checkOpts{}, errors.New("trusted material is required for keyless verification")
	}

	sanMatcher, err := verify.NewSANMatcher(subject, subjectRegex)
	if err != nil {
		return checkOpts{}, fmt.Errorf("invalid subject matcher: %w", err)
	}

	issuerMatcher, err := verify.NewIssuerMatcher(issuer, "")
	if err != nil {
		return checkOpts{}, fmt.Errorf("invalid issuer matcher: %w", err)
	}

	identity, err := verify.NewCertificateIdentity(
		sanMatcher, issuerMatcher, certificate.Extensions{})
	if err != nil {
		return checkOpts{}, fmt.Errorf("invalid certificate identity: %w", err)
	}

	return checkOpts{trustedMaterial: trustedMaterial, identity: identity}, nil
}

// publicKeyCheckOpts returns the options for a signature by a key. Neither the
// transparency log nor timestamps are checked.
func publicKeyCheckOpts(publicKey signature.Verifier) checkOpts {
	return checkOpts{publicKey: publicKey}
}

func (co checkOpts) keyless() bool { return co.publicKey == nil }

// verify verifies entity against the artifact.
func (co checkOpts) verify(
	entity verify.SignedEntity, artifactPolicyOption verify.ArtifactPolicyOption,
) error {
	var (
		trustedMaterial root.TrustedMaterial
		verifierOptions []verify.VerifierOption
		policyOptions   []verify.PolicyOption
	)

	if co.keyless() {
		trustedMaterial = co.trustedMaterial
		verifierOptions = []verify.VerifierOption{
			verify.WithSignedCertificateTimestamps(1),
			verify.WithTransparencyLog(1),
		}

		rekorV2Only, err := hasOnlyRekorV2Entries(entity)
		if err != nil {
			return err
		}

		if rekorV2Only {
			// Rekor v2 entries carry no integrated time, so the certificate's
			// validity is checked against a signed timestamp.
			verifierOptions = append(verifierOptions, verify.WithSignedTimestamps(1))
		} else {
			verifierOptions = append(verifierOptions, verify.WithIntegratedTimestamps(1))
		}

		policyOptions = []verify.PolicyOption{verify.WithCertificateIdentity(co.identity)}
	} else {
		key := root.NewExpiringKey(co.publicKey, time.Time{}, time.Time{})
		trustedMaterial = root.NewTrustedPublicKeyMaterial(
			func(string) (root.TimeConstrainedVerifier, error) { return key, nil })
		verifierOptions = []verify.VerifierOption{verify.WithNoObserverTimestamps()}
		policyOptions = []verify.PolicyOption{verify.WithKey()}
	}

	verifier, err := verify.NewVerifier(trustedMaterial, verifierOptions...)
	if err != nil {
		return fmt.Errorf("failed to create verifier: %w", err)
	}

	_, err = verifier.Verify(entity, verify.NewPolicy(artifactPolicyOption, policyOptions...))
	if err != nil {
		return fmt.Errorf("verify the signature: %w", err)
	}

	return nil
}

// hasOnlyRekorV2Entries reports whether every transparency log entry of entity
// comes from Rekor v2, whose entries have no integrated time. A mix of v1 and v2
// entries is treated as v1.
func hasOnlyRekorV2Entries(entity verify.SignedEntity) (bool, error) {
	entries, err := entity.TlogEntries()
	if err != nil {
		return false, fmt.Errorf("failed to get transparency log entries: %w", err)
	}

	var hasV1, hasV2 bool

	for _, entry := range entries {
		if entry.IntegratedTime().IsZero() {
			hasV2 = true
		} else {
			hasV1 = true
		}
	}

	return hasV2 && !hasV1, nil
}

// verifyImage verifies image as Talos's VerifyImage does, in its order:
//
//  1. OCI referrers that are Sigstore bundles; when there are any, one of them
//     must verify, and nothing else is tried.
//  2. The bundle tag, sha256-<digest>, for bundles stored as a tag.
//  3. The legacy signature tag, sha256-<digest>.sig.
func verifyImage(ctx context.Context, image string, co checkOpts) (string, error) {
	ref, err := name.ParseReference(image)
	if err != nil {
		return "", fmt.Errorf("failed to parse image reference: %w", err)
	}

	opts := []remote.Option{
		remote.WithContext(ctx), remote.WithAuthFromKeychain(login.Keychain),
		remote.WithTransport(login.Transport{Registry: ref.Context().RegistryStr()}),
	}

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
		return verifyBundleReferrers(repo, bundleRefs, artifactPolicyOption, co, opts)
	}

	// Step 2: the bundle tag, for new-style bundles stored as a tag.
	verified, result, bundleErr := verifyFromBundleTag(
		repo, imageDigest, artifactPolicyOption, co, opts)
	if verified {
		if bundleErr != nil {
			return "", errors.Join(referrersErr, bundleErr)
		}

		return result, nil
	}

	// Step 3: the legacy .sig tag.
	result, legacyErr := verifyFromLegacySigTag(repo, imageDigest, co, opts)
	if legacyErr != nil {
		return "", fmt.Errorf("no valid signature found: %w",
			errors.Join(referrersErr, bundleErr, legacyErr))
	}

	return result, nil
}

// bundleReferrers returns the referrers of image that are Sigstore bundles of
// the one type Talos asks for.
func bundleReferrers(image name.Digest, opts []remote.Option) ([]ggcrv1.Descriptor, error) {
	index, err := remote.Referrers(image, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to list referrers: %w", err)
	}

	raw, err := index.RawManifest()
	if err != nil {
		return nil, fmt.Errorf("failed to list referrers: %w", err)
	}

	if len(raw) > maxReferrersSize {
		return nil, fmt.Errorf("the list of referrers has %d bytes, more than %d",
			len(raw), maxReferrersSize)
	}

	// Unlike a manifest, the list may hold nothing after its JSON value.
	var manifest ggcrv1.IndexManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("failed to decode referrers: %w", err)
	}

	var bundleRefs []ggcrv1.Descriptor

	for i := range manifest.Manifests {
		if manifest.Manifests[i].ArtifactType == sigstoreBundleV03ArtifactType {
			bundleRefs = append(bundleRefs, manifest.Manifests[i])
		}
	}

	return bundleRefs, nil
}

func verifyBundleReferrers(
	repo name.Repository, referrers []ggcrv1.Descriptor,
	artifactPolicyOption verify.ArtifactPolicyOption, co checkOpts, opts []remote.Option,
) (string, error) {
	var failed error

	for _, referrer := range referrers {
		b, err := fetchBundleFromReferrer(repo, referrer, opts)
		if err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		if err := co.verify(b, artifactPolicyOption); err != nil {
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
	repo name.Repository, imageDigest ggcrv1.Hash,
	artifactPolicyOption verify.ArtifactPolicyOption, co checkOpts, opts []remote.Option,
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
		manifest, merr := manifestOf(desc)
		if merr != nil {
			return false, "", fmt.Errorf("failed to fetch bundle manifest: %w", merr)
		}

		bundleLayers = bundleLayersOf(manifest)
	case types.OCIImageIndex:
		if bundleLayers, skipped, err = indexedLayers(repo, desc, opts); err != nil {
			return false, "", err
		}
	default:
		return false, "", nil
	}

	if len(bundleLayers) == 0 {
		return false, "", skipped
	}

	result, err := verifyBundleLayers(repo, bundleLayers, artifactPolicyOption, co, opts)
	if err != nil {
		err = errors.Join(skipped, err)
	}

	return true, result, err
}

// indexedLayers returns the bundle layers of the images the index of repo that
// desc holds lists, and why it could not read those it skipped.
func indexedLayers(
	repo name.Repository, desc *remote.Descriptor, opts []remote.Option,
) (layers []ggcrv1.Descriptor, skipped, err error) {
	if err = short(desc); err != nil {
		return nil, nil, fmt.Errorf("failed to fetch bundle index: %w", err)
	}

	index, err := ggcrv1.ParseIndexManifest(bytes.NewReader(desc.Manifest))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch bundle index: %w", err)
	}

	for _, m := range index.Manifests[:min(maxLayers, len(index.Manifests))] {
		if m.MediaType != types.OCIManifestSchema1 {
			continue
		}

		manifest, err := fetchManifest(repo.Digest(m.Digest.String()), opts)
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
	repo name.Repository, imageDigest ggcrv1.Hash,
	co checkOpts, opts []remote.Option,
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

	manifest, err := manifestOf(desc)
	if err != nil {
		return "", fmt.Errorf("failed to fetch .sig manifest: %w", err)
	}

	layers := manifest.Layers[:min(maxLayers, len(manifest.Layers))]

	return verifyLegacyLayers(repo, layers, imageDigest, co, opts)
}

func verifyBundleLayers(
	repo name.Repository, layers []ggcrv1.Descriptor,
	artifactPolicyOption verify.ArtifactPolicyOption, co checkOpts, opts []remote.Option,
) (string, error) {
	var failed error

	for _, layer := range layers {
		b, err := fetchBundleFromLayer(repo, layer, opts)
		if err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		if err := co.verify(b, artifactPolicyOption); err != nil {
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
	repo name.Repository, layers []ggcrv1.Descriptor, imageDigest ggcrv1.Hash,
	co checkOpts, opts []remote.Option,
) (string, error) {
	var failed error

	for _, layer := range layers {
		sig, err := buildLegacySignature(repo, layer, co, opts)
		if err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		if err := co.verify(sig, verify.WithArtifact(bytes.NewReader(sig.payload))); err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		// The signed payload must name the image being verified.
		if err := verifyClaim(sig.payload, imageDigest); err != nil {
			failed = errors.Join(failed, err)

			continue
		}

		bundleVerified := len(sig.tlogEntries) > 0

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
	manifest, err := fetchManifest(repo.Digest(referrer.Digest.String()), opts)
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

// legacySignature is a legacy cosign signature, a layer of a .sig tag, as a
// signed entity of sigstore-go. With a Rekor bundle it carries what a v0.1
// Sigstore bundle does: a signature over the simple signing payload, the signing
// certificate, and a transparency log entry with a promise of its inclusion.
type legacySignature struct {
	verify.BaseSignedEntity

	verificationContent verify.VerificationContent
	signatureContent    *sgbundle.MessageSignature
	tlogEntries         []*tlog.Entry

	payload []byte
}

// HasInclusionPromise reports whether a log promised to include the signature.
func (s *legacySignature) HasInclusionPromise() bool { return len(s.tlogEntries) > 0 }

// VerificationContent returns the certificate or key the signature is by.
func (s *legacySignature) VerificationContent() (verify.VerificationContent, error) {
	return s.verificationContent, nil
}

// SignatureContent returns the signature.
func (s *legacySignature) SignatureContent() (verify.SignatureContent, error) {
	return s.signatureContent, nil
}

// TlogEntries returns the signature's transparency log entries.
func (s *legacySignature) TlogEntries() ([]*tlog.Entry, error) { return s.tlogEntries, nil }

// Timestamps returns no signed timestamp, which the format has none of.
func (*legacySignature) Timestamps() ([][]byte, error) { return nil, nil }

// Version returns the version of the Sigstore bundle that carries the same.
func (*legacySignature) Version() (string, error) { return "v0.1", nil }

// rekorBundle is the Rekor bundle of a legacy signature's annotation.
type rekorBundle struct {
	SignedEntryTimestamp []byte `json:"SignedEntryTimestamp"`
	Payload              struct {
		Body           string `json:"body"`
		IntegratedTime int64  `json:"integratedTime"`
		LogIndex       int64  `json:"logIndex"`
		LogID          string `json:"logID"`
	} `json:"Payload"`
}

func (b *rekorBundle) tlogEntry() (*tlog.Entry, error) {
	body, err := base64.StdEncoding.DecodeString(b.Payload.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to decode Rekor bundle body: %w", err)
	}

	logID, err := hex.DecodeString(b.Payload.LogID)
	if err != nil {
		return nil, fmt.Errorf("failed to decode Rekor bundle log ID: %w", err)
	}

	var kindVersion struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
	}

	if err = json.Unmarshal(body, &kindVersion); err != nil {
		return nil, fmt.Errorf("failed to parse Rekor bundle body: %w", err)
	}

	entry, err := tlog.ParseTransparencyLogEntry(&rekorpb.TransparencyLogEntry{
		LogIndex: b.Payload.LogIndex,
		LogId:    &protocommon.LogId{KeyId: logID},
		KindVersion: &rekorpb.KindVersion{
			Kind:    kindVersion.Kind,
			Version: kindVersion.APIVersion,
		},
		IntegratedTime: b.Payload.IntegratedTime,
		InclusionPromise: &rekorpb.InclusionPromise{
			SignedEntryTimestamp: b.SignedEntryTimestamp,
		},
		CanonicalizedBody: body,
	})
	if err != nil {
		return nil, fmt.Errorf("read the transparency log entry: %w", err)
	}

	return entry, nil
}

// buildLegacySignature returns the signature of layer, whose content is the
// simple signing payload, what was signed, and whose annotations hold the
// signature, the certificate and the Rekor bundle. For a public key the last two
// are ignored, as neither the transparency log nor timestamps are checked.
func buildLegacySignature(
	repo name.Repository, layer ggcrv1.Descriptor, co checkOpts, opts []remote.Option,
) (*legacySignature, error) {
	b64sig, ok := layer.Annotations[signatureAnnotationKey]
	if !ok {
		return nil, errors.New("missing signature annotation")
	}

	rawSig, err := base64.StdEncoding.DecodeString(b64sig)
	if err != nil {
		return nil, fmt.Errorf("failed to decode signature annotation: %w", err)
	}

	signedPayload, err := fetchBlob(repo, layer, maxPayloadSize, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch signature layer: %w", err)
	}

	payloadDigest := sha256.Sum256(signedPayload)
	sig := &legacySignature{
		signatureContent: sgbundle.NewMessageSignature(payloadDigest[:], "sha256", rawSig),
		payload:          signedPayload,
	}

	if !co.keyless() {
		sig.verificationContent = &sgbundle.PublicKey{}

		return sig, nil
	}

	sig.verificationContent, sig.tlogEntries, err = legacyKeylessMaterial(layer.Annotations)
	if err != nil {
		return nil, err
	}

	return sig, nil
}

// legacyKeylessMaterial reads the signing certificate and the transparency log
// entry from a layer's annotations. Intermediate certificates come from the
// trusted root, so the annotation that holds a chain is not read.
func legacyKeylessMaterial(
	annotations map[string]string,
) (verify.VerificationContent, []*tlog.Entry, error) {
	certPEM, ok := annotations[certificateAnnotationKey]
	if !ok {
		return nil, nil, errors.New("missing certificate annotation")
	}

	certs, err := cryptoutils.UnmarshalCertificatesFromPEM([]byte(certPEM))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse certificate annotation: %w", err)
	}

	if len(certs) == 0 {
		return nil, nil, errors.New("no certificate in certificate annotation")
	}

	bundleJSON, ok := annotations[bundleAnnotationKey]
	if !ok {
		return nil, nil, errors.New("missing Rekor bundle annotation")
	}

	var rb rekorBundle
	if err = json.Unmarshal([]byte(bundleJSON), &rb); err != nil {
		return nil, nil, fmt.Errorf("failed to parse Rekor bundle annotation: %w", err)
	}

	entry, err := rb.tlogEntry()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to convert Rekor bundle: %w", err)
	}

	return sgbundle.NewCertificate(certs[0]), []*tlog.Entry{entry}, nil
}

// verifyClaim fails unless signedPayload, already verified, names the image of
// imageDigest.
func verifyClaim(signedPayload []byte, imageDigest ggcrv1.Hash) error {
	var claim payload.SimpleContainerImage
	if err := json.Unmarshal(signedPayload, &claim); err != nil {
		return fmt.Errorf("failed to parse signed payload: %w", err)
	}

	if found := claim.Critical.Image.DockerManifestDigest; found != imageDigest.String() {
		return fmt.Errorf("invalid or missing digest in claim: %s", found)
	}

	return nil
}

// fetchManifest returns the manifest at ref, read as an image's whatever its
// type says it is, as Talos reads it.
func fetchManifest(ref name.Reference, opts []remote.Option) (*ggcrv1.Manifest, error) {
	desc, err := remote.Get(ref, opts...)
	if err != nil {
		return nil, fmt.Errorf("get %s: %w", ref, err)
	}

	return manifestOf(desc)
}

// manifestOf returns the manifest desc holds.
func manifestOf(desc *remote.Descriptor) (*ggcrv1.Manifest, error) {
	if err := short(desc); err != nil {
		return nil, err
	}

	manifest, err := ggcrv1.ParseManifest(bytes.NewReader(desc.Manifest))
	if err != nil {
		return nil, fmt.Errorf("read the manifest: %w", err)
	}

	return manifest, nil
}

// short fails for a manifest longer than Talos reads.
func short(desc *remote.Descriptor) error {
	if len(desc.Manifest) > maxManifestSize {
		return fmt.Errorf("the manifest has %d bytes, more than %d",
			len(desc.Manifest), maxManifestSize)
	}

	return nil
}

// fetchBlob returns the content of blob layer of repo, up to limit bytes.
func fetchBlob(
	repo name.Repository, layer ggcrv1.Descriptor, limit int64, opts []remote.Option,
) ([]byte, error) {
	l, err := remote.Layer(repo.Digest(layer.Digest.String()), opts...)
	if err != nil {
		return nil, fmt.Errorf("find blob %s: %w", layer.Digest, err)
	}

	rc, err := l.Compressed()
	if err != nil {
		return nil, fmt.Errorf("open blob %s: %w", layer.Digest, err)
	}

	defer rc.Close() //nolint:errcheck // a read-only body: a close error changes nothing

	content, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil, fmt.Errorf("read blob %s: %w", layer.Digest, err)
	}

	return content, nil
}
