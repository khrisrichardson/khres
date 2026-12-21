// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
)

// The module imports each package that contributes to
// kustomization.BuiltElsewhere, so its Roots leave a Talos fleet's nodes to
// Talos and keep every other root.
func TestBuiltElsewhere(t *testing.T) {
	// fleetNode is a node in today's layout, its fleet three above it.
	const fleetNode = "fleets/a/nodes/worker/w1"

	files := tree.Files{
		fleetNode + "/kustomization.yaml": "resources:\n- role.yaml\n",
		fleetNode + "/role.yaml":          "version: v1alpha1\nmachine:\n  type: worker\n",
		app + "/kustomization.yaml":       "resources:\n- web.yaml\n",
		app + "/web.yaml":                 "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: web\n",
	}

	roots, err := discovery.Collection(kustomization.Roots)
	if err != nil {
		t.Fatal(err)
	}

	found, err := roots.Items(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	got := slices.Sorted(maps.Keys(found))
	if want := []string{app}; !slices.Equal(got, want) {
		t.Errorf("Roots = %q, want %q", got, want)
	}
}
