// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

const (
	// released is the content of the release asset these tests verify.
	released = "released"
	// unverified is in the error of a bundle that is not what its rule asks for.
	unverified = "verify the bundle"
)

// releaseHost stands in for the host of GitHub's releases: it has the files of served, by URL,
// answers refused with a 403, and keeps what it was asked for.
type releaseHost struct {
	served  map[string]string
	refused string
	asked   []string
}

// RoundTrip answers req.
func (h *releaseHost) RoundTrip(req *http.Request) (*http.Response, error) {
	address := req.URL.String()
	h.asked = append(h.asked, address)

	status, body := http.StatusOK, h.served[address]

	switch {
	case address == h.refused:
		status = http.StatusForbidden
	case body == "":
		status = http.StatusNotFound
	}

	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}, nil
}

// hosts has h answer each request of the test.
func (h *releaseHost) hosts(t *testing.T) {
	t.Helper()

	usual := http.DefaultTransport
	http.DefaultTransport = h

	t.Cleanup(func() { http.DefaultTransport = usual })
}

// tool returns the asset whose content is released.
func tool() *asset.Asset {
	digest := sha256.Sum256([]byte(released))

	return &asset.Asset{
		Owner: "o", Repo: "x", Tag: "v1.0.0", Name: "tool.tar.gz",
		Digest: "sha256:" + hex.EncodeToString(digest[:]),
	}
}

// trusting returns a verifier whose trusted root is ts.
func trusting(ts *testSigstore) *verifier {
	v := newVerifier()
	v.trusted = func() (root.TrustedMaterial, error) { return ts, nil }

	return v
}

// ruled returns the rules of a policy file of that name, written as body.
func ruled(t *testing.T, file, body string) []policy.Rule {
	t.Helper()

	rules, err := policy.Parse("apiVersion: v1alpha1\nkind: " + policy.Kind + "\nrules:\n" + body)
	noError(t, err)

	for i := range rules {
		rules[i].File = file
	}

	return rules
}

// signedBy returns a rule for image that names a keyless signer.
func signedBy(image, subject string) string {
	return fmt.Sprintf("- image: %s\n  keyless:\n    issuer: %s\n    subject: %s\n",
		image, testIssuer, subject)
}

// A release asset is accepted when its bundle, under either name, is of its digest and by whom
// the rule names, and is otherwise refused, saying why.
func TestRelease(t *testing.T) {
	ts := newTestSigstore(t)
	of := tool().Repository()
	asks := []string{tool().URL() + ".sigstore.json", tool().URL() + ".bundle"}

	s := ts.sign(t, []byte(released), testSubject, testIssuer)
	bundle := s.bundle(t, ts)
	s = ts.sign(t, []byte("another"), testSubject, testIssuer)
	ofAnother := s.bundle(t, ts)
	s = newTestSigstore(t).sign(t, []byte(released), testSubject, testIssuer)
	untrusted := s.bundle(t, ts)

	for what, tc := range map[string]struct {
		rule   string
		served map[string]string
		want   string
		asked  []string
	}{
		"by its signer": {
			rule: signedBy(of, testSubject), served: map[string]string{asks[0]: bundle}, asked: asks[:1],
		},
		"by its signer, under the older name": {
			rule: signedBy(of, testSubject), served: map[string]string{asks[1]: bundle}, asked: asks,
		},
		"signed by another": {
			rule:   signedBy(of, "someone-else@example.com"),
			served: map[string]string{asks[0]: bundle}, asked: asks[:1],
			want: "; the bundle is signed by " + testSubject + ", from " + testIssuer,
		},
		"a bundle of another file": {
			rule: signedBy(of, testSubject), served: map[string]string{asks[0]: ofAnother},
			asked: asks[:1], want: unverified,
		},
		"an authority nobody trusts": {
			rule: signedBy(of, testSubject), served: map[string]string{asks[0]: untrusted},
			asked: asks[:1], want: unverified,
		},
		"no bundle": {
			rule: signedBy(of, testSubject), asked: asks,
			want: "publishes no Sigstore bundle beside it (.sigstore.json, .bundle)",
		},
		"no bundle to read": {
			rule: signedBy(of, testSubject), served: map[string]string{asks[0]: "{", asks[1]: bundle},
			asked: asks[:1], want: "parse " + asks[0],
		},
		"a bundle too long": {
			rule:   signedBy(of, testSubject),
			served: map[string]string{asks[0]: bundle + strings.Repeat(" ", maxBundleSize)},
			asked:  asks[:1], want: "is larger than",
		},
		"passed over": {rule: "- image: " + of + "\n  skip: true\n"},
		"denied": {
			rule: "- image: " + of + "\n  deny: true\n", want: "denied by the rule for " + of,
		},
		"a rule of a key": {
			rule:   "- image: " + of + "\n  publicKey:\n    certificate: key\n",
			served: map[string]string{asks[0]: bundle}, asked: asks[:1],
			want: "the rule for " + of + " is not keyless",
		},
		"a rule of no subject": {
			rule:   "- image: " + of + "\n  keyless:\n    issuer: " + testIssuer + "\n",
			served: map[string]string{asks[0]: bundle}, asked: asks[:1],
			want: "the rule for " + of + ": ",
		},
	} {
		t.Run(what, func(t *testing.T) {
			host := &releaseHost{served: tc.served}
			host.hosts(t)

			err := trusting(ts).release(t.Context(), ruled(t, "policy.yaml", tc.rule), tool())
			if _, none := errors.AsType[noRuleError](err); none {
				t.Errorf("release() = %v; want a rule found", err)
			}

			refuses(t, err, tc.want)

			if err != nil && !strings.HasPrefix(err.Error(), tool().URL()+": ") {
				t.Errorf("release() = %v; want the asset named first", err)
			}

			if !slices.Equal(host.asked, tc.asked) {
				t.Errorf("release() asked for %q, want %q", host.asked, tc.asked)
			}
		})
	}
}

// An asset no rule governs is refused as such, and its signer named when its bundle says who.
func TestReleaseNoRule(t *testing.T) {
	ts := newTestSigstore(t)
	s := ts.sign(t, []byte(released), testSubject, testIssuer)
	(&releaseHost{served: map[string]string{tool().URL() + ".bundle": s.bundle(t, ts)}}).hosts(t)

	err := trusting(ts).release(t.Context(),
		ruled(t, "policy.yaml", signedBy("github.com/o/other", testSubject)), tool())
	if _, none := errors.AsType[noRuleError](err); !none {
		t.Errorf("release() = %v; want a noRuleError", err)
	}

	refuses(t, err, "governs "+tool().Repository()+": add one naming its signer; "+
		"the bundle is signed by "+testSubject)
}

// An asset is neither accepted nor refused when its bundle or the trusted root could not be read.
func TestReleaseUnread(t *testing.T) {
	ts := newTestSigstore(t)
	s := ts.sign(t, []byte(released), testSubject, testIssuer)
	rules := ruled(t, "policy.yaml", signedBy(tool().Repository(), testSubject))
	served := map[string]string{tool().URL() + ".bundle": s.bundle(t, ts)}

	(&releaseHost{served: served, refused: tool().URL() + ".sigstore.json"}).hosts(t)

	if err := trusting(ts).release(t.Context(), rules, tool()); !unreachable(err) {
		t.Errorf("release() with a bundle refused = %v; want it unverified", err)
	}

	(&releaseHost{served: served}).hosts(t)

	v := newVerifier()
	v.trusted = func() (root.TrustedMaterial, error) { return nil, errTrustedRoot }

	if err := v.release(t.Context(), rules, tool()); !unreachable(err) {
		t.Errorf("release() with no trusted root = %v; want it unverified", err)
	}
}

// The rule of each policy file must hold, in whichever the one that doesn't is.
func TestReleaseFiles(t *testing.T) {
	ts := newTestSigstore(t)
	s := ts.sign(t, []byte(released), testSubject, testIssuer)
	(&releaseHost{served: map[string]string{tool().URL() + ".bundle": s.bundle(t, ts)}}).hosts(t)

	of := tool().Repository()

	for _, files := range [][]string{{"first.yaml", "second.yaml"}, {"second.yaml", "first.yaml"}} {
		holds := ruled(t, files[0], signedBy(of, testSubject))
		refuses(t, trusting(ts).release(t.Context(), holds, tool()), "")

		rules := slices.Concat(holds, ruled(t, files[1], signedBy(of, "someone-else@example.com")))
		refuses(t, trusting(ts).release(t.Context(), rules, tool()), unverified)
	}
}

// An asset is verified once against a rule, and again for another digest or another rule.
func TestReleaseOnce(t *testing.T) {
	ts := newTestSigstore(t)
	s := ts.sign(t, []byte(released), testSubject, testIssuer)
	host := &releaseHost{served: map[string]string{
		tool().URL() + ".sigstore.json": s.bundle(t, ts),
	}}
	host.hosts(t)

	of, v := tool().Repository(), trusting(ts)
	holds := ruled(t, "policy.yaml", signedBy(of, testSubject))
	moved := tool()
	moved.Digest = "sha256:" + strings.Repeat("0", len(talosDigest)-len("sha256:"))

	for _, tc := range []struct {
		asset *asset.Asset
		rules []policy.Rule
		want  string
		asked int
	}{
		{tool(), holds, "", 1},
		{tool(), holds, "", 1},
		{moved, holds, unverified, 2},
		{moved, holds, unverified, 2},
		{tool(), ruled(t, "policy.yaml", signedBy(of, "someone-else@example.com")), "signed by", 3},
	} {
		refuses(t, v.release(context.Background(), tc.rules, tc.asset), tc.want)

		if len(host.asked) != tc.asked {
			t.Errorf("release() has asked %d times, want %d", len(host.asked), tc.asked)
		}
	}
}
