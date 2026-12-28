// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// overlay is the directory of the kustomization the tests find in, which
// builds on a base.
const overlay = "env/overlay"

// kustomized is the workspace the tests find in: an overlay that names a
// base, a resource and a remote base, and the base it names.
var kustomized = tree.Files{
	overlay + "/kustomization.yaml": "resources:\n- ../base\n- extra.yaml\n" +
		"- github.com/org/repo/base\n",
	"env/base/kustomization.yml": "resources:\n- deployment.yaml\n",
}

// A kustomization's directory, and each local file or directory it names, are
// found as themselves and as everything below them; a remote one is not.
func TestReferenced(t *testing.T) {
	got, err := referenced(t.Context(), kustomized)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"env/base", "env/base/**", "env/base/deployment.yaml", "env/base/deployment.yaml/**",
		overlay + "/**", overlay + "/extra.yaml", overlay + "/extra.yaml/**",
	}
	if !slices.Equal(got, want) {
		t.Errorf("referenced = %q, want %q", got, want)
	}
}

// Importing the package registers References, which the engine then finds.
func TestRegistered(t *testing.T) {
	if err := discovery.Unregistered([]string{References}); err != nil {
		t.Fatal(err)
	}

	found, err := discovery.Discover(t.Context(), kustomized, []string{References})
	if err != nil {
		t.Fatal(err)
	}

	if len(found[References]) == 0 {
		t.Errorf("Discover found nothing for %s", References)
	}
}
