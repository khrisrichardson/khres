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
