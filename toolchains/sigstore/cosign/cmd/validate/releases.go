// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/verify"

	release "github.com/khrisrichardson/khres/toolchains/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/sigstore/cosign/pkg/policy"
	"github.com/khrisrichardson/khres/toolchains/sigstore/cosign/pkg/sigstore"
)

// release verifies the Sigstore bundle published beside a release asset against the
// pinned digest and the first rule that governs the asset's repository. The bundle
// itself needs no pin: it is checked against that digest and Sigstore's trusted
// root. With no rule, it names the bundle's signer, the rule to add once the signer
// is the one the project says it is.
func (v *verifier) release(ctx context.Context, rules []policy.Rule, a *release.Asset) error {
	r, ok := policy.Match(rules, a.Repository())
	k := key(r, a.URL()+"@"+a.Digest)
	if err, seen := v.checked[k]; seen {
		return err
	}
	err := v.verifyRelease(ctx, r, ok, a)
	if err != nil {
		err = fmt.Errorf("%s: %w", a.URL(), err)
	}
	v.checked[k] = err
	return err
}

func (v *verifier) verifyRelease(
	ctx context.Context, r policy.Rule, governed bool, a *release.Asset,
) error {
	// A rule that skips or denies decides without a bundle, which a project
	// that signs nothing does not publish.
	switch {
	case governed && r.Skip:
		return nil
	case governed && r.Deny:
		return fmt.Errorf("denied by the rule for %s", r.Image)
	}
	b, err := fetchBundle(ctx, a.URL())
	if err != nil {
		return err
	}
	switch {
	case !governed:
		return fmt.Errorf("no rule of %s governs %s: add one naming its signer%s",
			policy.File, a.Repository(), signerOf(b))
	case r.Keyless == nil:
		return fmt.Errorf("the rule for %s is not keyless, which a release asset's bundle "+
			"needs", r.Image)
	}
	trusted, err := v.trusted()
	if err != nil {
		return fmt.Errorf("get the trusted root: %w", err)
	}
	verifier, err := verify.NewVerifier(trusted,
		verify.WithSignedCertificateTimestamps(1),
		verify.WithTransparencyLog(1),
		verify.WithObserverTimestamps(1))
	if err != nil {
		return err
	}
	identity, err := verify.NewShortCertificateIdentity(
		r.Keyless.Issuer, "", r.Keyless.Subject, r.Keyless.SubjectRegex)
	if err != nil {
		return fmt.Errorf("the rule for %s: %w", r.Image, err)
	}
	digest, err := hex.DecodeString(strings.TrimPrefix(a.Digest, "sha256:"))
	if err != nil {
		return fmt.Errorf("digest %s: %w", a.Digest, err)
	}
	if _, err := verifier.Verify(b, verify.NewPolicy(
		verify.WithArtifactDigest("sha256", digest), verify.WithCertificateIdentity(identity),
	)); err != nil {
		return fmt.Errorf("the rule for %s: %w%s", r.Image, err, signerOf(b))
	}
	return nil
}

// fetchBundle returns the Sigstore bundle published beside the asset at url, under
// the first of sigstore.BundleSuffixes the release has.
func fetchBundle(ctx context.Context, url string) (*bundle.Bundle, error) {
	for _, suffix := range sigstore.BundleSuffixes {
		data, found, err := get(ctx, url+suffix)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		b, err := sigstore.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", url+suffix, err)
		}
		return b, nil
	}
	return nil, fmt.Errorf("the release publishes no Sigstore bundle beside it (%s)",
		strings.Join(sigstore.BundleSuffixes, ", "))
}

// get returns the body at url, with found false when there is none.
func get(ctx context.Context, url string) (body []byte, found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("get %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, false, nil
	default:
		return nil, false, fmt.Errorf("get %s: %s", url, resp.Status)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBundleSize))
	return body, err == nil, err
}

// signerOf describes the keyless signer a bundle's certificate names, for an error,
// or nothing when it names none.
func signerOf(b *bundle.Bundle) string {
	identity, issuer, err := sigstore.Signer(b)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("; the bundle is signed by %s, from %s", identity, issuer)
}
