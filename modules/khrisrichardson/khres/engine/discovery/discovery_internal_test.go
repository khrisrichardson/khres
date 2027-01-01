// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// WithDiscovered puts what each discovery found where its stand-in stood,
// with what the discovery reads to find it, and changes nothing that reads
// none.

// moduleFile is a file of a Go module the tests find.
const moduleFile = "c/a.yaml"

func TestWithDiscovered(t *testing.T) {
	withMarked(t)
	withModules(t)

	found := map[string][]string{
		marked:  {"a/env.yaml"},
		modules: {"k/**"},
	}
	reads := []string{goSources, marked, modules}
	f := WithDiscovered(model.Files{Inputs: reads}, found)
	want := slices.Concat(
		model.YAMLFiles, []string{goMods, goSources, "a/env.yaml", "k/**"},
	)

	if !slices.Equal(f.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}

	g := WithDiscovered(model.Files{Inputs: model.AllFiles}, found)
	if !slices.Equal(g.Inputs, model.AllFiles) {
		t.Errorf("Inputs = %q", g.Inputs)
	}

	if want := []string{goSources, marked, modules}; !slices.Equal(reads, want) {
		t.Error("WithDiscovered changed what it was given")
	}
}

// The patterns a Files reads hold their order, whatever its Discoveries find among them,
// so one that leaves files out leaves them out, and one after it takes them in again.
func TestFoundInOrder(t *testing.T) {
	withModules(t)

	const (
		kept = "c/kept.yaml"
		root = "d.yaml"
	)

	files := []string{"c/go.mod", moduleFile, "c/b.yaml", kept, root}
	f := model.Files{Inputs: []string{root, modules, "!c/*", kept}}
	found := map[string][]string{modules: {"c/*.yaml"}}

	for name, got := range map[string]model.Files{
		"WithDiscovered": WithDiscovered(f, found),
		"WithFound":      WithFound(f, found, found),
	} {
		read, err := tree.Select(files, got.Read(), nil)
		if err != nil {
			t.Fatal(err)
		}

		if want := []string{kept, root}; !slices.Equal(read, want) {
			t.Errorf("%s: %q read %q, want %q", name, got.Inputs, read, want)
		}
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
	withMarked(t)
	withModules(t)

	before := map[string][]string{modules: {moduleFile, "c/p.yaml"}}
	after := map[string][]string{modules: {moduleFile, "c/q.yaml"}}
	reads := []string{modules, model.Attributes}
	f := WithFound(model.Files{Inputs: reads}, before, after)

	want := []string{"c/p.yaml", moduleFile, "c/q.yaml", model.Attributes}
	if !slices.Equal(f.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}

	g := WithFound(model.Files{Inputs: []string{marked}}, before, after)
	if len(g.Inputs) != 0 {
		t.Errorf("Inputs = %q, want none: nothing found", g.Inputs)
	}
}

// Refound says whether a discovery a Files reads found something different,
// and ignores the discoveries it does not read.
func TestRefound(t *testing.T) {
	before := map[string][]string{modules: {moduleFile}, marked: {"f.yaml"}}
	same := map[string][]string{modules: {moduleFile}, marked: {"g.yaml"}}

	f := model.Files{Inputs: []string{modules, model.Attributes}}
	if Refound(f, before, same) {
		t.Error("Refound = true for a discovery f does not read")
	}

	moved := map[string][]string{modules: {moduleFile, "c/b.yaml"}}
	if !Refound(f, before, moved) {
		t.Error("Refound = false for a file found only after")
	}
}

// standIn is the stand-in the tests register and read, other another, and
// read the pattern of what each reads.
const (
	standIn = "x:files"
	other   = "x:other"
	read    = "**/x"
)

// Two owners may each register a stand-in of the same name, beside one that names no
// owner, and each is found by its own. One that an owner registers twice is refused.
func TestAddOwned(t *testing.T) {
	r := map[string]Discovery{}

	for _, name := range []string{
		standIn, "example.com/x:files", "example.com/x/v2:files", "git.example.org/~a/X.y:files",
		"example.net:files",
	} {
		d := Discovery{
			StandsIn: name, From: []string{read},
			Find: func(context.Context, tree.Tree) ([]string, error) { return []string{name}, nil },
		}
		if err := add(r, &d); err != nil {
			t.Errorf("add refused %s: %v", name, err)

			continue
		}

		if Literal(name) {
			t.Errorf("%s is read as a path", name)
		}

		found, err := r[name].Find(t.Context(), nil)
		if err != nil || !slices.Equal(found, []string{name}) {
			t.Errorf("%s found %q, %v", name, found, err)
		}

		if err := add(r, &d); err == nil || !strings.Contains(err.Error(), name+" is registered twice") {
			t.Errorf("add of %s again = %v, want it refused", name, err)
		}
	}
}

// A stand-in is registered once, in the form scheme:name or owner:name, by a Discovery
// that reads and finds something; any other registration is refused.
func TestAdd(t *testing.T) {
	find := func(context.Context, tree.Tree) ([]string, error) { return nil, nil }
	good := Discovery{StandsIn: standIn, From: []string{read}, Find: find}

	for name, d := range map[string]Discovery{
		"pattern":  {StandsIn: read, From: good.From, Find: find},
		"no find":  {StandsIn: other, From: good.From},
		"no from":  {StandsIn: other, Find: find},
		"twice":    good,
		"no name":  {StandsIn: "x:", From: good.From, Find: find},
		"no colon": {StandsIn: "x", From: good.From, Find: find},
		"no host":  {StandsIn: "x/y:files", From: good.From, Find: find},
		"a glob":   {StandsIn: "example.com/*:files", From: good.From, Find: find},
		"no owned": {StandsIn: "example.com/x:", From: good.From, Find: find},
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
// pattern of files and a registered stand-in are not. The engine registers
// none of its own, so one whose owner the process does not import, such as
// the files Go packages embed, is unregistered.
func TestUnregistered(t *testing.T) {
	withModules(t)

	if err := Unregistered([]string{"**/*.go", modules}); err != nil {
		t.Errorf("Unregistered = %v, want nil", err)
	}

	const embeds = "go:embed"
	if err := Unregistered([]string{embeds}); err == nil ||
		!strings.HasPrefix(err.Error(), embeds+": ") {
		t.Errorf("Unregistered = %v, want an error naming %s", err, embeds)
	}

	err := Unregistered([]string{standIn, "**/*.go", standIn})
	if err == nil || !strings.HasPrefix(err.Error(), standIn+": ") {
		t.Errorf("Unregistered = %v, want an error naming x:files once", err)
	}
}

// collectionKind is the collection the tests register.
const collectionKind = "x:items"

// items finds the items of the collection the tests register: two, whose
// patterns overlap.
func items(context.Context, tree.Tree) (map[string][]string, error) {
	return map[string][]string{"a": {belowA, shared}, "b": {"b/**", shared}}, nil
}

// shared is the pattern both items of the collection the tests register read.
const shared = "c/**"

// A collection is registered once, with an item finder and no Find of its
// own, which add derives; any other registration is refused.
func TestAddCollection(t *testing.T) {
	find := func(context.Context, tree.Tree) ([]string, error) { return nil, nil }
	good := Discovery{StandsIn: collectionKind, From: []string{read}, Items: items}

	for name, d := range map[string]Discovery{
		"twice":          good,
		"no item finder": {StandsIn: other, From: good.From},
		"find":           {StandsIn: other, From: good.From, Items: items, Find: find},
		"no from":        {StandsIn: other, Items: items},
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

// A collection's Find is the patterns of what every item reads, so a Files
// that reads its stand-in reads every item's files.
func TestCollectionFind(t *testing.T) {
	r := map[string]Discovery{}

	d := Discovery{StandsIn: collectionKind, From: []string{read}, Items: items}
	if err := add(r, &d); err != nil {
		t.Fatal(err)
	}

	got, err := r[collectionKind].Find(t.Context(), tree.Files{})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{belowA, "b/**", shared}; !slices.Equal(got, want) {
		t.Errorf("Find = %q, want %q", got, want)
	}
}

// Collection returns a registered collection, and refuses a kind no package
// registers and a stand-in that is no collection.
func TestCollection(t *testing.T) {
	if _, err := Collection(collectionKind); err == nil ||
		!strings.HasPrefix(err.Error(), collectionKind+": ") {
		t.Errorf("Collection = %v, want an error naming %s", err, collectionKind)
	}

	withModules(t)

	if _, err := Collection(modules); err == nil {
		t.Errorf("Collection(%s) refused nothing, which is no collection", modules)
	}
}

// Registered lists each Discovery once, in the order of its stand-in.
// The engine registers none of its own.
func TestRegistered(t *testing.T) {
	if got := Registered(); len(got) != 0 {
		t.Errorf("Registered has %d before the tests register any, want none", len(got))
	}

	withModules(t)
	withMarked(t)

	got := Registered()

	byStandIn := func(a, b Discovery) int { return strings.Compare(a.StandsIn, b.StandsIn) }
	if !slices.IsSortedFunc(got, byStandIn) {
		t.Error("Registered is not in the order of its stand-ins")
	}

	if len(got) != 2 {
		t.Errorf("Registered has %d, want the 2 the test registers", len(got))
	}
}
