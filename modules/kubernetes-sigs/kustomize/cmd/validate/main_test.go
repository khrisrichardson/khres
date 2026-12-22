// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
)

// The module imports each package that contributes to
// kustomization.BuiltElsewhere, so Build leaves a Talos fleet's nodes to
// Talos and builds every other root.
func TestBuiltElsewhere(t *testing.T) {
	// fleetNode is a node in today's layout, its fleet three above it.
	const fleetNode = "fleets/a/nodes/worker/w1"

	files := tree.Files{
		fleetNode + "/kustomization.yaml": "resources:\n- role.yaml\n",
		fleetNode + "/role.yaml":          "version: v1alpha1\nmachine:\n  type: worker\n",
		app + "/kustomization.yaml":       "resources:\n- web.yaml\n",
		app + "/web.yaml":                 "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: web\n",
	}

	got, err := kustomization.Kustomizes(t.Context(), files, []string{fleetNode, app})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{app}; !slices.Equal(got, want) {
		t.Errorf("Kustomizes = %q, want %q", got, want)
	}
}
