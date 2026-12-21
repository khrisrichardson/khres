// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// elsewhereBuilt is the open stand-in the tests register, for files something
// other than its owner builds; roots is a Discovery that excludes it, finding
// each directory with a root file; rootItems is a collection that excludes it,
// with an item for each such directory.
const (
	elsewhereBuilt = "test:built-elsewhere"
	roots          = "test:roots"
	rootItems      = "test:root-items"
)

// The files the tests' contributions and roots read.
const (
	nodeFiles  = "**/node.yaml"
	fleetFiles = "**/fleet.yaml"
	rootFiles  = "**/root.yaml"
	nodeNear   = "**/near.yaml"
)

// dirsOf returns a Find that returns the directory of each file of source the
// patterns match.
func dirsOf(patterns ...string) func(context.Context, tree.Tree) ([]string, error) {
	return func(ctx context.Context, source tree.Tree) ([]string, error) {
		files, err := source.Matching(ctx, patterns)
		if err != nil {
			return nil, err
		}

		var out []string
		for _, f := range files {
			out = append(out, path.Dir(f))
		}

		return out, nil
	}
}

// withOpen registers elsewhereBuilt open, with a contribution for each of
// contributions, until t ends.
func withOpen(t *testing.T, contributions ...Discovery) {
	t.Helper()

	if err := add(registry, &Discovery{StandsIn: elsewhereBuilt, Open: true}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { delete(registry, elsewhereBuilt) })

	for i := range contributions {
		if err := addContribution(registry, &contributions[i]); err != nil {
			t.Fatal(err)
		}
	}
}

// nodes and fleets are two packages' contributions to elsewhereBuilt.
var (
	nodes = Discovery{
		StandsIn: elsewhereBuilt, From: []string{nodeFiles}, Within: []string{nodeNear},
		Find: dirsOf(nodeFiles),
	}
	fleets = Discovery{
		StandsIn: elsewhereBuilt, From: []string{fleetFiles}, Find: dirsOf(fleetFiles),
	}
)

// openFiles is a workspace with a node, a fleet and two roots, one of them in
// the node's directory.
var openFiles = tree.Files{
	"a/node.yaml":  "",
	"b/fleet.yaml": "",
	"a/root.yaml":  "",
	"c/root.yaml":  "",
}

// An open stand-in reads what every contribution reads and finds what any of
// them finds.
func TestOpenComposes(t *testing.T) {
	withOpen(t, nodes, fleets)

	d := registry[elsewhereBuilt]
	if want := []string{fleetFiles, nodeFiles}; !slices.Equal(d.From, want) {
		t.Errorf("From = %q, want %q", d.From, want)
	}

	if want := []string{nodeNear}; !slices.Equal(d.Within, want) {
		t.Errorf("Within = %q, want %q", d.Within, want)
	}

	got, err := d.Find(t.Context(), openFiles)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("Find = %q, want %q", got, want)
	}
}

// A contribution to a stand-in no package registers, or to one that is not
// open, is refused; so is an open registration that sets what contributions
// give it, and a contribution that sets more than they may.
func TestContributeRefuses(t *testing.T) {
	r := map[string]Discovery{}
	if err := add(r, &Discovery{StandsIn: elsewhereBuilt, Open: true}); err != nil {
		t.Fatal(err)
	}

	closed := Discovery{StandsIn: standIn, From: []string{read}, Find: dirsOf(read)}
	if err := add(r, &closed); err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]Discovery{
		"unregistered": {StandsIn: other, From: nodes.From, Find: nodes.Find},
		"not open":     {StandsIn: standIn, From: nodes.From, Find: nodes.Find},
		"without find": {StandsIn: elsewhereBuilt, From: nodes.From},
		"without from": {StandsIn: elsewhereBuilt, Find: nodes.Find},
		"optional":     {StandsIn: elsewhereBuilt, From: nodes.From, Find: nodes.Find, Optional: true},
	} {
		if err := addContribution(r, &c); err == nil {
			t.Errorf("%s: addContribution refused nothing", name)
		}
	}

	if err := add(map[string]Discovery{}, &Discovery{
		StandsIn: elsewhereBuilt, Open: true, Find: nodes.Find,
	}); err == nil {
		t.Error("add accepted an open stand-in that sets its own Find")
	}

	invalid = nil

	t.Cleanup(func() { invalid = nil })

	Contribute(&Discovery{StandsIn: other, From: nodes.From, Find: nodes.Find})

	if err := Unregistered(nil); err == nil || !strings.Contains(err.Error(), other) {
		t.Errorf("Unregistered = %v, want the refused contribution to %s", err, other)
	}
}

// An open stand-in no package contributes to finds nothing, and Resolve does
// not refuse what reads it.
func TestOpenWithoutContributions(t *testing.T) {
	withOpen(t)

	whole, _, err := Resolve(t.Context(), model.Files{Inputs: []string{elsewhereBuilt, goMods}},
		func(model.Files) tree.Tree { return openFiles })
	if err != nil {
		t.Fatalf("Resolve = %v, want nothing refused", err)
	}

	if want := []string{goMods}; !slices.Equal(whole.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", whole.Inputs, want)
	}
}

// withRoots registers roots and rootItems, both excluding elsewhereBuilt,
// until t ends; each records the patterns of the source it is handed.
func withRoots(t *testing.T, seen *[]string) {
	t.Helper()

	find := func(ctx context.Context, source tree.Tree) ([]string, error) {
		all, err := source.Matching(ctx, []string{"**"})
		if err != nil {
			return nil, err
		}

		*seen = all

		return dirsOf(rootFiles)(ctx, source)
	}
	items := func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
		dirs, err := dirsOf(rootFiles)(ctx, source)
		if err != nil {
			return nil, err
		}

		out := map[string][]string{}
		for _, dir := range dirs {
			out[dir] = []string{dir + "/**"}
		}

		return out, nil
	}

	excluded := []string{elsewhereBuilt}
	for _, d := range []*Discovery{
		{StandsIn: roots, From: []string{rootFiles}, Find: find, Excluding: excluded},
		{StandsIn: rootItems, From: []string{rootFiles}, Items: items, Excluding: excluded},
	} {
		if err := add(registry, d); err != nil {
			t.Fatal(err)
		}
	}

	t.Cleanup(func() {
		delete(registry, roots)
		delete(registry, rootItems)
	})
}

// A Discovery that excludes a stand-in finds nothing at or under what that
// one finds, reads its files to find it, and is handed them; a collection
// drops each item whose key lies there.
func TestExcluding(t *testing.T) {
	withOpen(t, nodes, fleets)

	var seen []string

	withRoots(t, &seen)

	var asked []string

	whole, _, err := Resolve(t.Context(), model.Files{Inputs: []string{roots}},
		func(f model.Files) tree.Tree {
			asked = f.Inputs

			return openFiles
		})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{fleetFiles, nodeFiles, rootFiles, "c"}; !slices.Equal(whole.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", whole.Inputs, want)
	}

	for _, p := range []string{nodeFiles, fleetFiles, nodeNear} {
		if !slices.Contains(asked, p) {
			t.Errorf("the tree Find was handed reads %q, without %s", asked, p)
		}
	}

	if len(seen) == 0 {
		t.Error("Find was not called")
	}

	c, err := Collection(rootItems)
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.Items(t.Context(), openFiles)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"c"}; !slices.Equal(slices.Sorted(maps.Keys(got)), want) {
		t.Errorf("items = %q, want %q", slices.Sorted(maps.Keys(got)), want)
	}
}

// A Discovery that excludes a stand-in no package registers cannot find.
func TestExcludingUnregistered(t *testing.T) {
	var seen []string

	withRoots(t, &seen)

	_, err := Discover(t.Context(), openFiles, []string{roots})
	if err == nil || !strings.Contains(err.Error(), elsewhereBuilt) {
		t.Errorf("Discover = %v, want an error naming %s", err, elsewhereBuilt)
	}

	if _, refused := errors.AsType[*ExaminedNothingError](err); refused {
		t.Error("an unregistered exclusion read as examining nothing")
	}
}

// WithDiscovered adds what the excluded stand-ins read, since a change to it
// changes what is found.
func TestWithDiscoveredExcluding(t *testing.T) {
	withOpen(t, nodes)

	var seen []string

	withRoots(t, &seen)

	f := WithDiscovered(model.Files{Inputs: []string{roots}}, map[string][]string{roots: {"c"}})
	if want := []string{nodeFiles, rootFiles, "c"}; !slices.Equal(f.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}
}
