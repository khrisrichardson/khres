// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package claims_test

import (
	"slices"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/transform/claims"
)

// Only the functions that claim a setter move pins: one that does not answer
// --claims, as the kustomize formatter does not, claims none, and is left
// out, and the rest keep their order.
func TestMoving(t *testing.T) {
	claimed := [][]string{{"ghcr.io/o/r"}, nil, {}, {"https://github.com/o/r.git", "x"}}
	if got := claims.Moving(claimed); !slices.Equal(got, []int{0, 3}) {
		t.Errorf("Moving = %v, want [0 3]", got)
	}
}

// The setters a pin transformer may claim leave out those derived from a file
// of the workspace, once each and sorted.
func TestClaimable(t *testing.T) {
	pins := []khrespins.Pin{
		{Setter: "b"}, {Setter: "dagger.toml@digest"}, {Setter: "a"}, {Setter: "b"},
	}
	if got := claims.Claimable(pins); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Claimable = %q", got)
	}
}
