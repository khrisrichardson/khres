// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
)

// functionsTree is a workspace with a KRM function that serves a config API and
// builds on a library its go.mod replaces, a formatter that serves none, each
// where no convention puts it, and a module that is neither.
var functionsTree = tree.Files{
	"lib/go.mod":   "module example.com/lib\n",
	"lib/fn/fn.go": "package fn\n\nimport _ \"" + krmfunction.Framework + "\"\n",
	"lib/fn/fn.s":  "",

	"tools/pin/go.mod":          "module example.com/pin\n\nreplace example.com/lib => ../../lib\n",
	"tools/pin/config/types.go": "package config\n\n//go:embed crd.yaml\nvar crd string\n",
	"tools/pin/config/crd.yaml": "kind: CustomResourceDefinition\nspec:\n  group: pin.example.com\n",
	"tools/pin/run/main.go": "package main\n\nimport (\n\t_ \"example.com/lib/fn\"\n" +
		"\t_ \"example.com/pin/config\"\n)\n",

	"format/go.mod":  "module example.com/format\n",
	"format/main.go": "package main\n\nimport \"" + krmfunction.Framework + "\"\n",

	"other/go.mod":  "module example.com/other\n",
	"other/main.go": "package main\n",
}

// What the pin transformers are built from follows the KRM functions found,
// the formatter among them, each an item keyed by its module's directory: the
// packages of its own module, wherever it lies, and of the library its go.mod
// replaces, and nothing of another function's or of a module that holds none.
func TestTransformersFollowTheFunctions(t *testing.T) {
	got, err := transformers(t.Context(), functionsTree)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		"format": {"format/**/*.go", "format/**/go.mod", "format/**/go.sum"},
		"tools/pin": {
			"lib/**/*.go", "lib/**/go.mod", "lib/**/go.sum", "lib/fn/fn.s",
			"tools/pin/**/*.go", "tools/pin/**/go.mod", "tools/pin/**/go.sum",
			"tools/pin/config/crd.yaml", "tools/pin/config/crd.yaml/**",
		},
	}

	for _, patterns := range got {
		slices.Sort(patterns)
	}

	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("transformers =\n%q\nwant\n%q", got, want)
	}
}

// A function is found again, the same one, in the files its own item reads
// alone, which is all a check of that function holds.
func TestTransformersItemHoldsItsFunction(t *testing.T) {
	d, err := discovery.Collection(Transformers)
	if err != nil {
		t.Fatal(err)
	}

	items, err := d.Items(t.Context(), functionsTree)
	if err != nil {
		t.Fatal(err)
	}

	whole, err := krmfunction.Find(t.Context(), functionsTree)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range whole {
		files, err := functionsTree.Matching(t.Context(), items[want.Module])
		if err != nil {
			t.Fatal(err)
		}

		narrowed := tree.Files{}
		for _, f := range files {
			narrowed[f] = functionsTree[f]
		}

		got, err := krmfunction.Find(t.Context(), narrowed)
		if err != nil || !slices.Contains(got, want) {
			t.Errorf("Find in %s's own files = %+v, %v; want %+v", want.Module, got, err, want)
		}
	}
}

// FunctionSources finds what Transformers does, and a workspace with no KRM
// function does not refuse its reader, as it does a reader of Transformers.
func TestFunctionSources(t *testing.T) {
	d, err := discovery.Collection(Transformers)
	if err != nil {
		t.Fatal(err)
	}

	want, err := d.Find(t.Context(), functionsTree)
	if err != nil {
		t.Fatal(err)
	}

	got, err := functionSources(t.Context(), functionsTree)
	if err != nil || len(got) == 0 || !slices.Equal(got, want) {
		t.Errorf("functionSources = %q, %v, want %q", got, err, want)
	}

	none := func(model.Files) tree.Tree {
		return tree.Files{"other/go.mod": functionsTree["other/go.mod"]}
	}

	for standIn, refused := range map[string]bool{FunctionSources: false, Transformers: true} {
		_, _, err := discovery.Resolve(t.Context(), model.Files{Inputs: []string{standIn}}, none)
		if (err != nil) != refused {
			t.Errorf("Resolve of %s with no function = %v, want refused %t", standIn, err, refused)
		}
	}
}

// A reader of either stand-in finds what the functions are built from in only the
// files the stand-in says it reads, as the engine gives them, the assembly of the
// library among them.
func TestTransformersReadOnlyWhatTheySay(t *testing.T) {
	only := func(reads model.Files) tree.Tree {
		files, err := functionsTree.Matching(t.Context(), reads.Inputs)
		if err != nil {
			t.Fatal(err)
		}

		held := tree.Files{}
		for _, f := range files {
			held[f] = functionsTree[f]
		}

		return held
	}

	for _, standIn := range []string{Transformers, FunctionSources} {
		files, _, err := discovery.Resolve(t.Context(), model.Files{Inputs: []string{standIn}}, only)
		if err != nil {
			t.Fatal(err)
		}

		if !slices.Contains(files.Inputs, "lib/fn/fn.s") {
			t.Errorf("%s reads %q, want lib/fn/fn.s among them", standIn, files.Inputs)
		}
	}
}
