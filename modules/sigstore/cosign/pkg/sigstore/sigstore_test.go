// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package sigstore_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"math/big"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/sigstore"
)

func TestSigner(t *testing.T) {
	data, err := os.ReadFile("testdata/talosctl-linux-amd64.bundle")
	if err != nil {
		t.Fatal(err)
	}

	b, err := sigstore.Parse(data)
	if err != nil {
		t.Fatal(err)
	}

	identity, issuer, err := sigstore.Signer(b)
	if err != nil {
		t.Fatal(err)
	}

	if identity != "https://github.com/siderolabs/talos/.github/workflows/ci.yaml@refs/tags/v1.14.7" ||
		issuer != sigstore.GitHubActions {
		t.Errorf("Signer = %s, %s", identity, issuer)
	}

	data, err = os.ReadFile("testdata/gosec_2.30.0_checksums.txt.sigstore.json")
	if err != nil {
		t.Fatal(err)
	}

	if b, err = sigstore.Parse(data); err != nil {
		t.Fatal(err)
	}

	if _, _, err := sigstore.Signer(b); err == nil ||
		!strings.Contains(err.Error(), "signed with a key") {
		t.Errorf("a key-signed bundle: err = %v", err)
	}
}

func TestSignedByWorkflow(t *testing.T) {
	const (
		repo, tag = "o/x", "v1.2.3"
		workflow  = "https://github.com/o/x/.github/workflows/release.yml@refs/tags/v1.2.3"
	)
	for _, c := range []struct {
		identity, issuer, repo, tag string
		want                        bool
	}{
		{workflow, sigstore.GitHubActions, repo, tag, true},
		{workflow, "https://accounts.google.com", repo, tag, false},
		{workflow, sigstore.GitHubActions, "o/y", tag, false},
		{workflow, sigstore.GitHubActions, repo, "v1.2.4", false},
		{"https://github.com/o/x/README.md@refs/tags/v1.2.3", sigstore.GitHubActions, repo, tag, false},
		{
			"https://github.com/o/x/.github/workflows/release.yml@refs/heads/main",
			sigstore.GitHubActions, repo, tag, false,
		},
	} {
		if got := sigstore.SignedByWorkflow(c.identity, c.issuer, c.repo, c.tag); got != c.want {
			t.Errorf("SignedByWorkflow(%q, %q, %q, %q) = %v, want %v",
				c.identity, c.issuer, c.repo, c.tag, got, c.want)
		}
	}
}

// A release's bundle verifies against the root Sigstore publishes, for the artifact, the
// project and the tag it was made for alone.
func TestVerifyWorkflow(t *testing.T) {
	const (
		repo, tag = "siderolabs/talos", "v1.14.7"
		published = "testdata/talosctl-linux-amd64.bundle"
	)

	// sigstore-go's copy of the root, from its pkg/testing/data.
	trusted, err := root.NewTrustedRootFromPath("testdata/trusted_root.json")
	if err != nil {
		t.Fatal(err)
	}

	contents, err := os.ReadFile(published)
	if err != nil {
		t.Fatal(err)
	}

	signed, err := sigstore.Parse(contents)
	if err != nil {
		t.Fatal(err)
	}

	digest := digestOf(signed)

	for _, c := range []struct{ digest, repo, tag, want string }{
		{digest, repo, tag, ""},
		{"sha256:" + strings.Repeat("0", 64), repo, tag, "digest"},
		{digest, "siderolabs/omni", tag, "not by a workflow of siderolabs/omni"},
		{digest, repo, "v1.14.6", "at v1.14.6"},
		{"sha256:x", repo, tag, "digest sha256:x"},
	} {
		b, err := sigstore.Parse(contents)
		if err != nil {
			t.Fatal(err)
		}

		err = sigstore.VerifyWorkflow(b, trusted, c.digest, c.repo, c.tag)
		if c.want == "" && err != nil || c.want != "" &&
			(err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("VerifyWorkflow(%s, %s, %s) = %v; want %q", c.digest, c.repo, c.tag, err, c.want)
		}
	}
}

// A certificate that anybody made, naming the project's own workflow, and a changed signature
// under a real one are both refused.
func TestVerifyWorkflow_Forged(t *testing.T) {
	const (
		repo, tag = "siderolabs/talos", "v1.14.7"
		published = "testdata/talosctl-linux-amd64.bundle"
	)

	trusted, err := root.NewTrustedRootFromPath("testdata/trusted_root.json")
	if err != nil {
		t.Fatal(err)
	}

	contents, err := os.ReadFile(published)
	if err != nil {
		t.Fatal(err)
	}

	for name, forge := range map[string]func(*bundle.Bundle){
		"certificate": func(b *bundle.Bundle) {
			b.VerificationMaterial.GetCertificate().RawBytes = forged(t, b)
		},
		"signature": func(b *bundle.Bundle) { b.GetMessageSignature().Signature[9] ^= 1 },
	} {
		b, err := sigstore.Parse(contents)
		if err != nil {
			t.Fatal(err)
		}

		digest := digestOf(b)

		forge(b)

		identity, issuer, err := sigstore.Signer(b)
		if err != nil || !sigstore.SignedByWorkflow(identity, issuer, repo, tag) {
			t.Fatalf("a forged %s names %s from %s, %v; want the workflow", name, identity, issuer, err)
		}

		if err := sigstore.VerifyWorkflow(b, trusted, digest, repo, tag); err == nil {
			t.Errorf("a forged %s is accepted", name)
		}
	}
}

// digestOf returns the digest of the artifact b was made for.
func digestOf(b *bundle.Bundle) string {
	return "sha256:" + hex.EncodeToString(b.GetMessageSignature().GetMessageDigest().GetDigest())
}

// forged returns a certificate that names the signer of b and is of a key made here.
func forged(t *testing.T, b *bundle.Bundle) []byte {
	t.Helper()

	identity, issuer, err := sigstore.Signer(b)
	if err != nil {
		t.Fatal(err)
	}

	workflow, err := url.Parse(identity)
	if err != nil {
		t.Fatal(err)
	}

	extension, err := asn1.MarshalWithParams(issuer, "utf8")
	if err != nil {
		t.Fatal(err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), URIs: []*url.URL{workflow},
		NotBefore: now, NotAfter: now.Add(time.Hour),
		// Fulcio's extension for the OIDC issuer.
		ExtraExtensions: []pkix.Extension{
			{Id: asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 8}, Value: extension},
		},
	}

	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return certificate
}
