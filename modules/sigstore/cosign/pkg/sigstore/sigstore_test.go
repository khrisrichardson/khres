// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package sigstore_test

import (
	"os"
	"strings"
	"testing"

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
