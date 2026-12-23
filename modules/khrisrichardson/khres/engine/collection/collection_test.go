// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package collection

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	// apps is a collection, each .app file an item that reads itself.
	apps = "collectiontest:apps"
	// plugins stands for the .plugin files, which every item reads.
	plugins = "collectiontest:plugins"
	// unregistered is a stand-in no Discovery is registered for.
	unregistered = "collectiontest:none"
	// app is the file of the item a, and config one every item reads.
	app    = "a.app"
	config = "config"
)

// register registers apps and plugins, once however often the tests run.
var register = sync.OnceFunc(func() {
	discovery.Register(&discovery.Discovery{
		StandsIn: apps, From: []string{"**/*.app"},
		Items: func(_ context.Context, source tree.Tree) (map[string][]string, error) {
			out := map[string][]string{}
			for _, file := range named(source, ".app") {
				out[strings.TrimSuffix(file, ".app")] = []string{file}
			}

			return out, nil
		},
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: plugins, From: []string{"**/*.plugin"},
		Find: func(_ context.Context, source tree.Tree) ([]string, error) {
			return named(source, ".plugin"), nil
		},
	})
})

// named returns the files of source, a tree.Files, whose names end in suffix.
func named(source tree.Tree, suffix string) []string {
	var out []string

	files, _ := source.(tree.Files)
	for file := range files {
		if strings.HasSuffix(file, suffix) {
			out = append(out, file)
		}
	}

	slices.Sort(out)

	return out
}

// An item reads its own files and no other item's, the inputs that are
// patterns as they are, and what each that is a stand-in finds: a stand-in
// itself matches no file, so what it stands for would go unread.
func TestReads(t *testing.T) {
	register()

	root := tree.Files{app: "", "b.app": "", "one.plugin": "", "two.plugin": "", config: ""}
	files := declaration.Files{Collection: apps, Inputs: []string{config, plugins}}

	got, err := reads(t.Context(), root, files, "a")
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{app, config, "one.plugin", "two.plugin"}; !slices.Equal(got, want) {
		t.Errorf("reads = %q, want %q", got, want)
	}
}

// A key of no item, an input no package registers and a collection none
// registers are errors, not an item that reads less.
func TestReadsFails(t *testing.T) {
	register()

	root := tree.Files{app: ""}

	for name, c := range map[string]struct {
		files declaration.Files
		key   string
	}{
		"no such item":       {declaration.Files{Collection: apps}, "b"},
		"no such input":      {declaration.Files{Collection: apps, Inputs: []string{unregistered}}, "a"},
		"no such collection": {declaration.Files{Collection: unregistered}, "a"},
	} {
		if got, err := reads(t.Context(), root, c.files, c.key); err == nil {
			t.Errorf("%s: reads = %q, want an error", name, got)
		}
	}
}

// A collection with no items has one that says so and is refused, so its check
// fails and those of other collections still run. A real item is not refused.
func TestNothing(t *testing.T) {
	register()

	if got, want := keys(nil), []string{Nothing}; !slices.Equal(got, want) {
		t.Errorf("keys of no items = %q, want %q", got, want)
	}

	items := map[string][]string{"b": nil, "a": nil}
	if got, want := keys(items), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("keys = %q, want %q", got, want)
	}

	files := declaration.Files{Collection: apps}

	for key, want := range map[string]bool{Nothing: true, "a": false} {
		_, err := reads(t.Context(), tree.Files{app: ""}, files, key)
		if _, refused := errors.AsType[*discovery.ExaminedNothingError](err); refused != want {
			t.Errorf("reads of %q = %v, want refused %t", key, err, want)
		}
	}
}
