// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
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

	d := &Discovery{Within: []string{docsDirectory}}
	if got, want := d.Root(f).Inputs,
		[]string{model.Config, marked, docsDirectory}; !slices.Equal(got, want) {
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
