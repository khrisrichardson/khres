// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto"
	"crypto/ecdsa"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"github.com/sigstore/sigstore/pkg/signature"
)

// An image is held to what its rule asks: no signature when it skips or denies it, and otherwise
// one of the identity or the key it names.
func TestImageRules(t *testing.T) {
	ts := newTestSigstore(t)
	key, other := newKey(t), newKey(t)

	byKey := newImage(t)
	byKey.sign(t, key)

	keyless := newImage(t)
	s := ts.sign(t, keyless.toSign(t, formReferrer), testSubject, testIssuer)
	keyless.store(t, formReferrer, ts, &s)

	ofKey := func(i *signedImage, key *ecdsa.PrivateKey) string {
		encoded, err := cryptoutils.MarshalPublicKeyToPEM(key.Public())
		noError(t, err)

		return "- image: " + i.repo.Name() + "\n  publicKey:\n    certificate: |\n      " +
			strings.ReplaceAll(strings.TrimSpace(string(encoded)), "\n", "\n      ") + "\n"
	}

	for what, tc := range map[string]struct {
		of         *signedImage
		rule, want string
	}{
		"its key":     {of: byKey, rule: ofKey(byKey, key)},
		"another key": {byKey, ofKey(byKey, other), "no valid legacy signature"},
		"no key": {
			byKey, "- image: " + byKey.repo.Name() + "\n  publicKey:\n    certificate: none\n",
			"failed to unmarshal public key",
		},
		"its signer": {of: keyless, rule: signedBy(keyless.repo.Name(), testSubject)},
		"another signer": {
			keyless, signedBy(keyless.repo.Name(), "someone-else@example.com"), "no valid bundle referrer",
		},
		"denied": {
			keyless, "- image: " + keyless.repo.Name() + "\n  deny: true\n", "denied by the rule",
		},
		"passed over": {of: newImage(t), rule: "- image: \"*\"\n  skip: true\n"},
	} {
		t.Run(what, func(t *testing.T) {
			err := trusting(ts).image(t.Context(), ruled(t, "policy.yaml", tc.rule)[0], tc.of.ref())
			refuses(t, err, tc.want)

			if err != nil && !strings.Contains(err.Error(), "the rule for "+tc.of.repo.Name()) {
				t.Errorf("image() = %v; want the rule named", err)
			}
		})
	}

	v := newVerifier()
	v.trusted = func() (root.TrustedMaterial, error) { return nil, errTrustedRoot }

	rule := ruled(t, "policy.yaml", signedBy(keyless.repo.Name(), testSubject))[0]
	if err := v.image(t.Context(), rule, keyless.ref()); !unreachable(err) {
		t.Errorf("image() with no trusted root = %v; want it unverified", err)
	}

	rule.Keyless = nil
	refuses(t, trusting(ts).image(t.Context(), rule, keyless.ref()), "unsupported verifier type")
}

// A bundle tag that the registry refuses is not one that is absent.
func TestVerifyImageBundleTag(t *testing.T) {
	i := newImage(t)

	_, err := verifyImage(t.Context(), i.ref(), checkOpts{})
	refuses(t, err, "bundle tag not found")

	i.refused = i.tag("").TagStr()

	_, err = verifyImage(t.Context(), i.ref(), checkOpts{})
	if !unreachable(err) || !strings.Contains(err.Error(), "failed to resolve bundle tag") {
		t.Errorf("verifyImage() with the bundle tag refused = %v; want it unverified", err)
	}
}

// A legacy signature says whether a log has it.
func TestVerifyImageLogged(t *testing.T) {
	ts, key := newTestSigstore(t), newKey(t)

	verifier, err := signature.LoadVerifier(key.Public(), crypto.SHA256)
	noError(t, err)

	byKey := newImage(t)
	byKey.sign(t, key)

	how, err := verifyImage(t.Context(), byKey.ref(), publicKeyCheckOpts(verifier))
	noError(t, err)

	if !strings.Contains(how, "bundle verified false") {
		t.Errorf("verifyImage() by a key = %q; want no log", how)
	}

	keyless := newImage(t)
	s := ts.sign(t, keyless.toSign(t, formLegacy), testSubject, testIssuer)
	keyless.store(t, formLegacy, ts, &s)

	co, err := keylessCheckOpts(ts, testIssuer, testSubject, "")
	noError(t, err)

	how, err = verifyImage(t.Context(), keyless.ref(), co)
	noError(t, err)

	if !strings.Contains(how, "bundle verified true") {
		t.Errorf("verifyImage() keyless = %q; want a log", how)
	}

	for promised, entries := range map[bool][]*tlog.Entry{false: nil, true: {nil}} {
		if got := (&legacySignature{tlogEntries: entries}).HasInclusionPromise(); got != promised {
			t.Errorf("HasInclusionPromise() of %d entries = %t", len(entries), got)
		}
	}
}

// What is as long as Talos reads is read, and what is longer isn't.
func TestVerifyImageLongest(t *testing.T) {
	for size, read := range map[int]bool{maxManifestSize: true, maxManifestSize + 1: false} {
		if err := short(&remote.Descriptor{Manifest: make([]byte, size)}); (err == nil) != read {
			t.Errorf("short() of %d bytes = %v; want it read: %t", size, err, read)
		}
	}

	const none = `{"manifests":[]}`

	i := newImage(t)
	i.referrers = none + strings.Repeat(" ", maxReferrersSize-len(none))

	_, err := verifyImage(t.Context(), i.ref(), checkOpts{})
	refuses(t, err, "no valid signature found")

	if strings.Contains(err.Error(), "the list of referrers") {
		t.Errorf("verifyImage() = %v; want the list read", err)
	}
}
