// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discover

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// WithDiscovered puts what each discovery found where its stand-in stood,
// with what the discovery reads to find it, and changes nothing that reads
// none.

// clusterTemplate is a cluster template the tests find.
const clusterTemplate = "c/a.yaml"

func TestWithDiscovered(t *testing.T) {
	found := map[string][]string{
		workspace.GoEmbeds:            {"a/env.yaml"},
		workspace.KustomizeReferences: {"k/**"},
	}
	reads := slices.Concat(workspace.GoPackages, []string{workspace.KustomizeReferences})
	f := WithDiscovered(workspace.Files{Inputs: reads}, found)
	want := slices.Concat([]string{
		workspace.GoSources, workspace.GoMods, workspace.GoSums, "a/env.yaml", "k/**",
	}, kustomizations())
	slices.Sort(want)

	if !slices.Equal(f.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}

	g := WithDiscovered(workspace.Files{Inputs: workspace.AllFiles}, found)
	if !slices.Equal(g.Inputs, workspace.AllFiles) {
		t.Errorf("Inputs = %q", g.Inputs)
	}

	packages := []string{workspace.GoSources, workspace.GoMods, workspace.GoSums, workspace.GoEmbeds}
	if !slices.Equal(workspace.GoPackages, packages) {
		t.Error("WithDiscovered changed GoPackages")
	}
}

// Each discovery names what it stands in for, what it reads and how it finds.
func TestDiscoveriesStandIns(t *testing.T) {
	for _, d := range Discoveries {
		if d.StandsIn == "" || d.Find == nil || len(d.From) == 0 {
			t.Errorf("discovery %q is incomplete", d.StandsIn)
		}
	}
}

// WithFound puts what each discovery found, at either end of a change, where
// its stand-in stood, and nothing of what the discovery reads to find it.
func TestWithFound(t *testing.T) {
	before := map[string][]string{workspace.ClusterTemplates: {clusterTemplate, "c/p.yaml"}}
	after := map[string][]string{workspace.ClusterTemplates: {clusterTemplate, "c/q.yaml"}}
	reads := []string{workspace.ClusterTemplates, workspace.Attributes}
	f := WithFound(workspace.Files{Inputs: reads}, before, after)

	want := []string{workspace.Attributes, clusterTemplate, "c/p.yaml", "c/q.yaml"}
	if !slices.Equal(f.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}

	g := WithFound(workspace.Files{Inputs: []string{workspace.TalosFleets}}, before, after)
	if len(g.Inputs) != 0 {
		t.Errorf("Inputs = %q, want none: nothing found", g.Inputs)
	}
}

// Refound says whether a discovery a Files reads found something different,
// and ignores the discoveries it does not read.
func TestRefound(t *testing.T) {
	before := map[string][]string{
		workspace.ClusterTemplates: {clusterTemplate}, workspace.TalosFleets: {"f/**"},
	}
	same := map[string][]string{
		workspace.ClusterTemplates: {clusterTemplate}, workspace.TalosFleets: {"g/**"},
	}

	f := workspace.Files{Inputs: []string{workspace.ClusterTemplates, workspace.Attributes}}
	if Refound(f, before, same) {
		t.Error("Refound = true for a discovery f does not read")
	}

	moved := map[string][]string{workspace.ClusterTemplates: {clusterTemplate, "c/b.yaml"}}
	if !Refound(f, before, moved) {
		t.Error("Refound = false for a template found only after")
	}
}
