// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
)

// Only the roots inside no Talos fleet are kustomize's: a fleet's nodes are
// rendered, and its other roots built by nothing.
func TestOutsideFleets(t *testing.T) {
	a := fleet.Fleet{Root: "fleets/a", Nodes: []fleet.Node{{
		Role: "worker", Name: "worker-1", Path: "fleets/a/nodes/worker/worker-1",
	}}}

	got := outsideFleets([]string{
		"fleets/a/nodes/worker/worker-1",
		"fleets/a/extra",
		"fleets/patches/controlplane",
		"fleets/a-two",
		"deploy/app",
	}, []fleet.Fleet{a})
	if want := []string{
		"fleets/patches/controlplane", "fleets/a-two", "deploy/app",
	}; !slices.Equal(got, want) {
		t.Errorf("outsideFleets = %q, want %q", got, want)
	}
}
