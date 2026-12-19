// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// A version reads as a reader names it, whatever form its tag takes.
func TestVersion(t *testing.T) {
	for tag, want := range map[string]string{
		"v1.14.7":        "v1.14.7",
		"1.27.4-r0":      "1.27.4",
		"v1.0.0-beta.30": "v1.0.0-beta.30",
	} {
		if got := version(tag); got != want {
			t.Errorf("version(%q) = %q, want %q", tag, got, want)
		}
	}
}

// Only the functions that claim a setter move pins: one that does not answer
// --claims, as the kustomize formatter does not, claims none, and is left
// out, and the rest keep their order.
func TestMovesPins(t *testing.T) {
	claims := [][]string{{"ghcr.io/o/r"}, nil, {}, {"https://github.com/o/r.git", "x"}}
	if got := movesPins(claims); !slices.Equal(got, []int{0, 3}) {
		t.Errorf("movesPins = %v, want [0 3]", got)
	}
}

// The setters a pin transformer may claim leave out those derived from a file
// of the workspace, once each and sorted.
func TestClaimable(t *testing.T) {
	pins := []khrespins.Pin{
		{Setter: "b"}, {Setter: "dagger.toml@digest"}, {Setter: "a"}, {Setter: "b"},
	}
	if got := claimable(pins); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("claimable = %q", got)
	}
}
