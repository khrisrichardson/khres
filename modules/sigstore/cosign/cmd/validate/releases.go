// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/verify"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
	// Dagger's generated code in this package imports its own core.
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/sigstore"
)

// release verifies the Sigstore bundle published beside a release asset against the
// pinned digest and each rule that governs the asset's repository. The bundle
// itself needs no pin: it is checked against that digest and Sigstore's trusted
// root. With no rule, it names the bundle's signer, the rule to add once the signer
// is the one the project says it is.
func (v *verifier) release(ctx context.Context, rules []policy.Rule, a *asset.Asset) error {
	governing := policy.Governors(rules, a.Repository())
	if len(governing) == 0 {
		return v.releaseBy(ctx, policy.Rule{}, false, a)
	}

	var errs []error
	for _, r := range governing {
		errs = append(errs, v.releaseBy(ctx, r, true, a))
	}

	return errors.Join(errs...)
}

// releaseBy verifies a as release does, against r, once, or against no rule when governed is
// false.
func (v *verifier) releaseBy(
	ctx context.Context, r policy.Rule, governed bool, a *asset.Asset,
) error {
	k := key(r, a.URL()+"@"+a.Digest)
	if err, seen := v.checked[k]; seen {
		return err
	}

	err := v.verifyRelease(ctx, r, governed, a)
	if err != nil {
		err = fmt.Errorf("%s: %w", a.URL(), err)
	}

	v.checked[k] = err

	return err
}

func (v *verifier) verifyRelease(
	ctx context.Context, r policy.Rule, governed bool, a *asset.Asset,
) error {
	// A rule that skips or denies decides without a bundle, which a project
	// that signs nothing does not publish.
	switch {
	case governed && r.Deny:
		return fmt.Errorf("denied by the rule for %s", r.Image)
	case governed && r.Skip:
		return nil
	}

	b, err := fetchBundle(ctx, a.URL())
	if err != nil {
		return err
	}

	switch {
	case !governed:
		return noRuleError{fmt.Sprintf("no %s rule governs %s: add one naming its signer%s",
			policy.Kind, a.Repository(), signerOf(b))}
	case r.Keyless == nil:
		return fmt.Errorf("the rule for %s is not keyless, which a release asset's bundle "+
			"needs", r.Image)
	}

	trusted, err := v.trusted()
	if err != nil {
		return fmt.Errorf("get the trusted root: %w", err)
	}

	identity, err := verify.NewShortCertificateIdentity(
		r.Keyless.Issuer, "", r.Keyless.Subject, r.Keyless.SubjectRegex)
	if err != nil {
		return fmt.Errorf("the rule for %s: %w", r.Image, err)
	}

	if err := sigstore.Verify(b, trusted, a.Digest, &identity); err != nil {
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

// get returns the body at url, with found false when there is none. A body
// longer than maxBundleSize fails rather than being cut short.
func get(ctx context.Context, url string) (body []byte, found bool, err error) {
	body, _, err = fetch.Get(ctx, nil, url, nil, maxBundleSize)
	if errors.Is(err, fetch.ErrNotFound) {
		return nil, false, nil
	}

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
