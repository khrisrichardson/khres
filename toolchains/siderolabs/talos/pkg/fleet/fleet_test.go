// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"reflect"
	"testing"
)

const roleWorker = "worker"

func TestFromKustomizations(t *testing.T) {
	got := fromKustomizations([]string{
		"fleets/b/nodes/worker/w1/kustomization.yaml",
		"fleets/b/nodes/controlplane/cp2/kustomization.yaml",
		"fleets/b/nodes/controlplane/cp1/kustomization.yaml",
		"nodes/worker/solo/kustomization.yaml",
		"fleets/a/nodes/gpu/g1/kustomization.yaml",
	})

	want := []Fleet{
		{Root: ".", Nodes: []Node{{roleWorker, "solo"}}},
		{Root: "fleets/a", Nodes: []Node{{"gpu", "g1"}}},
		{Root: "fleets/b", Nodes: []Node{
			{"controlplane", "cp1"}, {"controlplane", "cp2"}, {roleWorker, "w1"},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fromKustomizations = %+v, want %+v", got, want)
	}
}

func TestLayout(t *testing.T) {
	f := Fleet{Root: "fleets/b"}

	n := Node{Role: roleWorker, Name: "w1"}
	if got := n.Dir(); got != "nodes/worker/w1" {
		t.Errorf("Dir = %q", got)
	}

	if got := f.RenderedDir() + "/" + n.RenderedFile(); got != "fleets/b/rendered/worker/w1.yaml" {
		t.Errorf("rendered file = %q", got)
	}
}

// Kustomizations and schematics are not Talos documents; every other YAML file is.
func TestDocument(t *testing.T) {
	for file, want := range map[string]bool{
		"base/installer.yaml":          true,
		"base/kustomization.yaml":      false,
		"schematic.yaml":               false,
		"workers/schematic.yaml":       false,
		"nodes/worker/w-1/volume.yaml": true,
	} {
		if got := Document(file); got != want {
			t.Errorf("Document(%q) = %v, want %v", file, got, want)
		}
	}
}
