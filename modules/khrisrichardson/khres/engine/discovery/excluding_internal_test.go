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

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// belowA is the pattern of everything below the directory a.
const belowA = "a/**"

// elsewhereBuilt is the stand-in the tests exclude, for files something other
// than roots' owner builds; roots is a Discovery that excludes it, finding
// each directory with a root file; rootItems is a collection that excludes it,
// with an item for each such directory.
const (
	elsewhereBuilt = "test:built-elsewhere"
	roots          = "test:roots"
	rootItems      = "test:root-items"
)

// The files elsewhereBuilt and roots read.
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
			out = append(out, tree.Exactly(path.Dir(f)))
		}

		return out, nil
	}
}

// withElsewhere registers elsewhereBuilt, which finds the directories of nodes
// and fleets, until t ends.
func withElsewhere(t *testing.T) {
	t.Helper()

	if err := add(registry, &Discovery{
		StandsIn: elsewhereBuilt, From: []string{nodeFiles, fleetFiles}, Within: []string{nodeNear},
		Find: dirsOf(nodeFiles, fleetFiles), Optional: true,
	}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { delete(registry, elsewhereBuilt) })
}

// rootsTree is a workspace with a node, a fleet and two roots, one of them in
// the node's directory.
var rootsTree = tree.Files{
	"a/node.yaml":  "",
	"b/fleet.yaml": "",
	"a/root.yaml":  "",
	"c/root.yaml":  "",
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
			out[tree.Plain(dir)] = []string{dir + "/**"}
		}

		return out, nil
	}

	excluded := []string{elsewhereBuilt}
	for _, d := range []*Discovery{
		{StandsIn: roots, From: []string{rootFiles}, Find: find, Excluding: excluded},
		{
			StandsIn: rootItems, From: []string{rootFiles}, Within: []string{rootFiles},
			Items: items, Excluding: excluded,
		},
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
	withElsewhere(t)

	var seen []string

	withRoots(t, &seen)

	var asked []string

	whole, _, err := Resolve(t.Context(), model.Files{Inputs: []string{roots}},
		func(f model.Files) tree.Tree {
			asked = f.Inputs

			return rootsTree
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

	got, err := c.Items(t.Context(), rootsTree)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"c"}; !slices.Equal(slices.Sorted(maps.Keys(got)), want) {
		t.Errorf("items = %q, want %q", slices.Sorted(maps.Keys(got)), want)
	}
}

// What a stand-in finds in a directory whose path means another as a pattern is
// taken out, and what is in the other is not.
func TestExcludingNamedAsPatterns(t *testing.T) {
	withElsewhere(t)

	var seen []string

	withRoots(t, &seen)

	source := tree.Files{"[ab]/node.yaml": "", "[ab]/root.yaml": "", "a/root.yaml": ""}

	found, err := Discover(t.Context(), source, []string{roots, rootItems})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"a"}; !slices.Equal(found[roots], want) {
		t.Errorf("%s finds %q, want %q", roots, found[roots], want)
	}

	if want := []string{belowA}; !slices.Equal(found[rootItems], want) {
		t.Errorf("%s finds %q, want %q", rootItems, found[rootItems], want)
	}
}

// A Discovery that excludes a stand-in no package registers cannot find.
func TestExcludingUnregistered(t *testing.T) {
	var seen []string

	withRoots(t, &seen)

	_, err := Discover(t.Context(), rootsTree, []string{roots})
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
	withElsewhere(t)

	var seen []string

	withRoots(t, &seen)

	f := WithDiscovered(model.Files{Inputs: []string{roots}}, map[string][]string{roots: {"c"}})
	if want := []string{fleetFiles, nodeFiles, rootFiles, "c"}; !slices.Equal(f.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}
}
