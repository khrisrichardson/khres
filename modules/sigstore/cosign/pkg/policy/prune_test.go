// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

const pruneInput = `# The file's own comment.
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
# The first rule's comment.
- image: ghcr.io/siderolabs/*
  keyless:
    issuer: https://token.actions.githubusercontent.com
# The second rule's comment,
# on two lines.
- image: github.com/siderolabs/talos
  skip: true
# The third rule's comment.
- image: ghcr.io/*
  skip: true
`

// TestGoverning checks that a rule governs only the refs it is first to match.
func TestGoverning(t *testing.T) {
	rules, err := policy.Parse(pruneInput)
	if err != nil {
		t.Fatal(err)
	}

	got := policy.Governing(rules, []string{
		"ghcr.io/siderolabs/kubelet@sha256:01", "ghcr.io/siderolabs/installer@sha256:02",
		"docker.io/library/alpine@sha256:03",
	})
	if len(got) != 1 || got[0].Image != "ghcr.io/siderolabs/*" {
		t.Errorf("Governing = %+v, want only ghcr.io/siderolabs/*", got)
	}
}

// TestPrune checks that Prune drops a rule with its comment, keeps the rest
// as written, and leaves a file it drops nothing from untouched.
func TestPrune(t *testing.T) {
	const talos = "github.com/siderolabs/talos"

	got, dropped, err := policy.Prune(pruneInput, func(r policy.Rule) bool { return r.Image != talos })
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Replace(pruneInput, `# The second rule's comment,
# on two lines.
- image: github.com/siderolabs/talos
  skip: true
`, "", 1)
	if got != want {
		t.Errorf("Prune =\n%s\nwant\n%s", got, want)
	}

	if len(dropped) != 1 || dropped[0].Image != talos || dropped[0].Line != 11 {
		t.Errorf("dropped = %+v, want the rule for %s at line 11", dropped, talos)
	}

	same, dropped, err := policy.Prune(pruneInput, func(policy.Rule) bool { return true })
	if err != nil || same != pruneInput || dropped != nil {
		t.Errorf("Prune keeping all = %q, %v, %v", same, dropped, err)
	}
}
