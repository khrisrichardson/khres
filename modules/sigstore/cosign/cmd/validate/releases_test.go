// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/bundle"
)

func TestSignerOf(t *testing.T) {
	data, err := os.ReadFile("testdata/talosctl-linux-amd64.bundle")
	if err != nil {
		t.Fatal(err)
	}

	b := &bundle.Bundle{}
	if err := b.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}

	want := "; the bundle is signed by " +
		"https://github.com/siderolabs/talos/.github/workflows/ci.yaml@refs/tags/v1.14.7, " +
		"from https://token.actions.githubusercontent.com"
	if got := signerOf(b); got != want {
		t.Errorf("signerOf = %q, want %q", got, want)
	}
}
