// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discover

import (
	"context"
	"slices"
	"strings"
	"testing"

	"dagger.io/dagger/core"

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
	for _, d := range Registered() {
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

	g := WithFound(workspace.Files{Inputs: []string{workspace.ShellScripts}}, before, after)
	if len(g.Inputs) != 0 {
		t.Errorf("Inputs = %q, want none: nothing found", g.Inputs)
	}
}

// Refound says whether a discovery a Files reads found something different,
// and ignores the discoveries it does not read.
func TestRefound(t *testing.T) {
	before := map[string][]string{
		workspace.ClusterTemplates: {clusterTemplate}, workspace.ShellScripts: {"f/**"},
	}
	same := map[string][]string{
		workspace.ClusterTemplates: {clusterTemplate}, workspace.ShellScripts: {"g/**"},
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

// standIn is the stand-in the tests register and read.
const standIn = "x:files"

// A stand-in is registered once, in the form scheme:name, by a Discovery
// that reads and finds something; any other registration is refused.
func TestAdd(t *testing.T) {
	find := func(context.Context, *core.Directory) ([]string, error) { return nil, nil }
	good := Discovery{StandsIn: standIn, From: []string{"**/x"}, Find: find}

	for name, d := range map[string]Discovery{
		"pattern":  {StandsIn: "**/x", From: good.From, Find: find},
		"no find":  {StandsIn: "x:other", From: good.From},
		"no from":  {StandsIn: "x:other", Find: find},
		"twice":    good,
		"no name":  {StandsIn: "x:", From: good.From, Find: find},
		"no colon": {StandsIn: "x", From: good.From, Find: find},
	} {
		r := map[string]Discovery{}
		if err := add(r, &good); err != nil {
			t.Fatal(err)
		}

		if err := add(r, &d); err == nil {
			t.Errorf("%s: add refused nothing", name)
		}
	}
}

// A stand-in no Discovery is registered for is an error, which names it; a
// pattern of files and a registered stand-in are not.
func TestUnregistered(t *testing.T) {
	if err := Unregistered([]string{"**/*.go", workspace.GoEmbeds}); err != nil {
		t.Errorf("Unregistered = %v, want nil", err)
	}

	err := Unregistered([]string{standIn, "**/*.go", standIn})
	if err == nil || !strings.HasPrefix(err.Error(), standIn+": ") {
		t.Errorf("Unregistered = %v, want an error naming x:files once", err)
	}
}

// Registered lists each Discovery once, in the order of its stand-in.
func TestRegistered(t *testing.T) {
	got := Registered()

	byStandIn := func(a, b Discovery) int { return strings.Compare(a.StandsIn, b.StandsIn) }
	if !slices.IsSortedFunc(got, byStandIn) {
		t.Error("Registered is not in the order of its stand-ins")
	}

	if len(got) != len(engine) {
		t.Errorf("Registered has %d, want the engine's %d", len(got), len(engine))
	}
}
