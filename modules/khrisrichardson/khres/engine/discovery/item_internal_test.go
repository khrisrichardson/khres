// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// TestItemReads checks that an item reads its own files, the inputs that are
// patterns, and what each stand-in among them finds in its place; that Root names all
// of them; and that an input no package registers is an error.
func TestItemReads(t *testing.T) {
	withMarked(t)

	own := []string{glossaryFile}
	f := model.Files{Inputs: []string{model.Config, marked}}

	d := &Discovery{From: []string{rootFiles}, Within: []string{docsDirectory}}
	if got, want := d.Root(f).Inputs,
		[]string{model.Config, marked, rootFiles, docsDirectory}; !slices.Equal(got, want) {
		t.Errorf("Root = %q, want %q", got, want)
	}

	root := tree.Files{model.Config: "", glossaryFile: "", moduleFile: markedLine, "d/b.yaml": ""}

	got, err := ItemReads(t.Context(), root, f, own)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{glossaryFile, model.Config, moduleFile}; !slices.Equal(got, want) {
		t.Errorf("ItemReads = %q, want %q", got, want)
	}

	unknown := model.Files{Inputs: []string{"test:unregistered"}}
	if got, err := ItemReads(t.Context(), root, unknown, own); err == nil {
		t.Errorf("ItemReads = %q, want an error", got)
	}
}

// TestRootFindsTheSameItems checks that a collection has the same items in the files
// Root names as in the whole workspace, when only the files of what it excludes, which
// its From names, say that one is not its own.
func TestRootFindsTheSameItems(t *testing.T) {
	withElsewhere(t)

	var seen []string

	withRoots(t, &seen)

	c, err := Collection(rootItems)
	if err != nil {
		t.Fatal(err)
	}

	files, err := rootsTree.Matching(t.Context(), c.Root(model.Files{}).Inputs)
	if err != nil {
		t.Fatal(err)
	}

	root := tree.Files{}
	for _, file := range files {
		root[file] = rootsTree[file]
	}

	for name, source := range map[string]tree.Tree{"the workspace": rootsTree, "Root": root} {
		items, err := c.Items(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}

		if got, want := slices.Sorted(maps.Keys(items)), []string{"c"}; !slices.Equal(got, want) {
			t.Errorf("items of %s = %q, want %q", name, got, want)
		}
	}
}
