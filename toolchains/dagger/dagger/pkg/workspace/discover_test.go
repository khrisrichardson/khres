// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"
)

// WithDiscovered puts what each discovery found where its stand-in stood,
// with what the discovery reads to find it, and changes nothing that reads
// none.

// template is a cluster template the tests find.
const template = "c/a.yaml"

func TestWithDiscovered(t *testing.T) {
	found := map[string][]string{GoEmbeds: {"a/env.yaml"}, KustomizeReferences: {"k/**"}}
	f := Files{Reads: slices.Concat(GoPackages, []string{KustomizeReferences})}.WithDiscovered(found)
	want := slices.Concat([]string{GoSources, GoMods, GoSums, "a/env.yaml", "k/**"}, kustomizations())
	slices.Sort(want)
	if !slices.Equal(f.Reads, want) {
		t.Errorf("Reads = %q, want %q", f.Reads, want)
	}
	if g := (Files{Reads: AllFiles}).WithDiscovered(found); !slices.Equal(g.Reads, AllFiles) {
		t.Errorf("Reads = %q", g.Reads)
	}
	if !slices.Equal(GoPackages, []string{GoSources, GoMods, GoSums, GoEmbeds}) {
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
	before := map[string][]string{ClusterTemplates: {template, "c/p.yaml"}}
	after := map[string][]string{ClusterTemplates: {template, "c/q.yaml"}}
	f := Files{Reads: []string{ClusterTemplates, Attributes}}.WithFound(before, after)
	want := []string{Attributes, template, "c/p.yaml", "c/q.yaml"}
	if !slices.Equal(f.Reads, want) {
		t.Errorf("Reads = %q, want %q", f.Reads, want)
	}
	if g := (Files{Reads: []string{TalosFleets}}).WithFound(before, after); len(g.Reads) != 0 {
		t.Errorf("Reads = %q, want none: nothing found", g.Reads)
	}
}

// Refound says whether a discovery a Files reads found something different,
// and ignores the discoveries it does not read.
func TestRefound(t *testing.T) {
	before := map[string][]string{ClusterTemplates: {template}, TalosFleets: {"f/**"}}
	same := map[string][]string{ClusterTemplates: {template}, TalosFleets: {"g/**"}}
	f := Files{Reads: []string{ClusterTemplates, Attributes}}
	if f.Refound(before, same) {
		t.Error("Refound = true for a discovery f does not read")
	}
	moved := map[string][]string{ClusterTemplates: {template, "c/b.yaml"}}
	if !f.Refound(before, moved) {
		t.Error("Refound = false for a template found only after")
	}
}
