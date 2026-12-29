// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/crate"
)

// The names this package keeps for package crate's answer as they do there.
func TestCrateNames(t *testing.T) {
	const name, page = "taplo-cli", "https://crates.io/crates/taplo-cli"

	if got, err := v1alpha1.NameFromURL(page); err != nil || got != name {
		t.Errorf("NameFromURL(%q) = %q, %v; want %q", page, got, err, name)
	}

	if !v1alpha1.ValidName(name) || v1alpha1.ValidName("") {
		t.Errorf("ValidName refuses %q, or takes an empty name", name)
	}

	if got, want := v1alpha1.IndexPath(name), crate.IndexPath(name); got != want {
		t.Errorf("IndexPath(%q) = %q, want %q", name, got, want)
	}

	got, want := v1alpha1.DownloadURL(name, "0.10.0"), crate.DownloadURL(name, "0.10.0")
	if got != want {
		t.Errorf("DownloadURL = %q, want %q", got, want)
	}

	if !v1alpha1.IsSetter(page) || v1alpha1.IsSetter(page+"?name") {
		t.Errorf("IsSetter refuses %q, or takes it with a suffix", page)
	}
}
