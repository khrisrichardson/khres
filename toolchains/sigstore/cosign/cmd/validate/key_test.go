// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/toolchains/sigstore/cosign/pkg/policy"
)

func TestKeyIgnoresWhereARuleIsWritten(t *testing.T) {
	const node = `apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
  - image: ghcr.io/siderolabs/*
    keyless:
      issuer: https://token.actions.githubusercontent.com
      subjectRegex: ^https://github.com/siderolabs/
`

	a, _, err := policy.Parse(node)
	if err != nil {
		t.Fatal(err)
	}

	b, _, err := policy.Parse("\n\n" + node)
	if err != nil {
		t.Fatal(err)
	}

	a[0].File, b[0].File = "a.yaml", "b.yaml"

	const ref = "ghcr.io/siderolabs/installer@sha256:0"
	if key(a[0], ref) != key(b[0], ref) {
		t.Errorf("the same rule from two nodes keys differently: %+v, %+v",
			key(a[0], ref), key(b[0], ref))
	}

	b[0].Keyless.Issuer = "https://accounts.google.com"
	if key(a[0], ref) == key(b[0], ref) {
		t.Error("rules with different issuers key the same")
	}
}
