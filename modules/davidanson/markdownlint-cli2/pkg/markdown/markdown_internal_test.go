// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The hand-written Markdown the tests find: one at the root, and one nested.
const (
	readme = "README.md"
	guide  = "docs/guide/install.md"
	// body is what each file holds; the tests read only paths.
	body = "# Title\n"
)

// documents is the workspace the tests find in: hand-written Markdown, at the
// root and nested, generated Markdown, and files that are no Markdown.
var documents = tree.Files{
	readme:                 body,
	guide:                  body,
	"docs/reference.md":    body,
	"docs/notes.txt":       "Notes.\n",
	"docs/guide/README":    body,
	declaration.Attributes: "docs/reference.md linguist-generated=true\n",
}

// Each hand-written Markdown file is an item, keyed by its path, that reads
// itself; generated Markdown is none.
func TestItems(t *testing.T) {
	got, err := items(t.Context(), documents)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		readme: {readme},
		guide:  {guide},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

// Importing the package registers the collection, which the engine then
// finds by its name.
func TestRegistered(t *testing.T) {
	d, err := discovery.Collection(Files)
	if err != nil {
		t.Fatal(err)
	}

	if d.Items == nil {
		t.Errorf("collection %s has no Items", Files)
	}
}
