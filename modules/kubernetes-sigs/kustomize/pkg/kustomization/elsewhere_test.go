// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
)

// Importing the package registers BuiltElsewhere, open, so with no package
// contributing to it kustomize builds every root.
func TestKustomizesNoContribution(t *testing.T) {
	if err := discovery.Unregistered([]string{BuiltElsewhere}); err != nil {
		t.Fatal(err)
	}

	roots := []string{overlay, "env/base"}

	got, err := Kustomizes(t.Context(), kustomized, roots)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got, roots) {
		t.Errorf("Kustomizes = %q, want %q", got, roots)
	}
}
