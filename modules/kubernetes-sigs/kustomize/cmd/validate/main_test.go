// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
)

// A fleet's nodes are rendered, any other root inside it is built by
// nothing, and every root outside a fleet is kustomize's.
func TestByBuilder(t *testing.T) {
	a := fleet.Fleet{Root: "fleets/a", Nodes: []fleet.Node{{
		Role: "worker", Name: "worker-1", Path: "fleets/a/nodes/worker/worker-1",
	}}}

	build, orphans := byBuilder([]string{
		"fleets/a/nodes/worker/worker-1",
		"fleets/a/extra",
		"fleets/patches/controlplane",
		"fleets/a-two",
		"deploy/app",
	}, []fleet.Fleet{a})
	if want := []string{
		"fleets/patches/controlplane", "fleets/a-two", "deploy/app",
	}; !slices.Equal(build, want) {
		t.Errorf("build = %q, want %q", build, want)
	}

	if want := []string{"fleets/a/extra"}; !slices.Equal(orphans, want) {
		t.Errorf("orphans = %q, want %q", orphans, want)
	}
}
