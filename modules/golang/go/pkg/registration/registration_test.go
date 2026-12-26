// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registration

import (
	"context"
	"errors"
	"go/ast"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	registry = "example.com/engine/registry"
	register = "Register"

	// The go.mod paths and files of the two modules every test workspace has.
	engineModule     = "engine/go.mod"
	engineModuleFile = "module example.com/engine\n"
	toolsModule      = "tools/go.mod"
	toolsModuleFile  = "module example.com/tools\n"
)

// source is a workspace of two modules: the registry's, and one whose
// packages register with it, or only look as if they do.
var source = tree.Files{
	engineModule: engineModuleFile,
	"engine/registry/registry.go": `package registry

func Register(string) {}

func init() { Register("its own") }
`,
	toolsModule: toolsModuleFile,
	"tools/named/named.go": `package named

import r "example.com/engine/registry"

func init() { r.Register("named") }
`,
	"tools/plain/plain.go": `package plain

import "example.com/engine/registry"

func init() {
	if true {
		registry.Register("plain")
	}
}
`,
	"tools/outside/outside.go": `package outside

import "example.com/engine/registry"

// Setup registers, but outside an init.
func Setup() { registry.Register("outside") }
`,
	"tools/other/other.go": `package other

import "example.com/elsewhere/registry"

func init() { registry.Register("another registry's") }
`,
	"tools/tested/tested.go": "package tested\n",
	"tools/tested/tested_test.go": `package tested

import "example.com/engine/registry"

func init() { registry.Register("a test's") }
`,
	"tools.go": "package tools\n",
}

func TestRegistrants(t *testing.T) {
	got, err := Registrants(t.Context(), source, Function{Package: registry, Name: register})
	if err != nil {
		t.Fatal(err)
	}

	want := []Package{
		{ImportPath: "example.com/tools/named", Dir: "tools/named"},
		{ImportPath: "example.com/tools/plain", Dir: "tools/plain"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Registrants = %+v, want %+v", got, want)
	}
}

func TestRegistrantsOfAnyFunction(t *testing.T) {
	files := tree.Files{
		"go.mod": "module example.com/one\n",
		"a/a.go": "package a\n\nimport \"example.com/engine/registry\"\n\n" +
			"func init() { registry.RegisterPart(nil) }\n",
	}

	got, err := Registrants(t.Context(), files,
		Function{Package: registry, Name: register},
		Function{Package: registry, Name: "RegisterPart"})
	if err != nil {
		t.Fatal(err)
	}

	if want := []Package{{ImportPath: "example.com/one/a", Dir: "a"}}; !slices.Equal(got, want) {
		t.Errorf("Registrants = %+v, want %+v", got, want)
	}
}

func TestRegistrantsRefusesNoFunction(t *testing.T) {
	if _, err := Registrants(t.Context(), source); err == nil {
		t.Error("Registrants of no function succeeded")
	}
}

func TestRegistrantsNeedsAModule(t *testing.T) {
	files := tree.Files{
		"a/a.go": "package a\n\nimport \"example.com/engine/registry\"\n\n" +
			"func init() { registry.Register(\"a\") }\n",
	}

	_, err := Registrants(t.Context(), files, Function{Package: registry, Name: register})
	if err == nil {
		t.Error("Registrants of a package in no module succeeded")
	}
}

func TestLocalName(t *testing.T) {
	const name = "registry"

	for _, importPath := range []string{"example.com/" + name, "example.com/" + name + "/v2", name} {
		if got := localName(&ast.ImportSpec{}, importPath); got != name {
			t.Errorf("localName(%q) = %q, want %q", importPath, got, name)
		}
	}
}

func TestFunctionOf(t *testing.T) {
	got, err := FunctionOf(Registrants)
	if err != nil {
		t.Fatal(err)
	}

	want := Function{Package: reflect.TypeFor[Function]().PkgPath(), Name: "Registrants"}
	if got != want {
		t.Errorf("FunctionOf = %+v, want %+v", got, want)
	}

	if _, err := FunctionOf(want); err == nil {
		t.Error("FunctionOf of a value that is no function succeeded")
	}

	if _, err := FunctionOf(func() {}); err == nil {
		t.Error("FunctionOf of a function literal succeeded")
	}
}

func TestImporters(t *testing.T) {
	files := tree.Files{
		engineModule:              engineModuleFile,
		"engine/reader/reader.go": "package reader\n",
		"engine/plan/plan.go": "package plan\n\n" +
			"import (\n\t\"fmt\"\n\n\tr \"example.com/engine/reader\"\n)\n",
		toolsModule:         toolsModuleFile,
		"tools/app/main.go": "package main\n\nimport \"example.com/engine/plan\"\n",
		"tools/lib/lib.go": "package lib\n\n" +
			"// Reader is named, not imported.\nconst Reader = \"example.com/engine/reader\"\n",
		"tools/tested/tested_test.go": "package tested\n\nimport _ \"example.com/engine/reader\"\n",
		"root.go":                     "package root\n",
	}

	got, err := Importers(t.Context(), files, "example.com/engine/reader")
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{"engine/plan": true, "tools/app": true}
	if !maps.Equal(got, want) {
		t.Errorf("Importers = %v, want %v", got, want)
	}

	if _, err := Importers(t.Context(), files, "example.com/elsewhere"); err == nil {
		t.Error("Importers of a package outside the workspace succeeded")
	}
}

// Importers finds an import in every form Go takes one, and none in a string. A file
// the go command leaves out need not parse, but any other must.
func TestImportersForms(t *testing.T) {
	const (
		reader = "example.com/engine/reader"
		file   = "a.go"
	)

	for name, tc := range map[string]struct {
		file, source string
		imports      bool
	}{
		"a comment after":     {file, "import \"" + reader + "\" /* c */\n", true},
		"a comment before":    {file, "import /* c */ \"" + reader + "\"\n", true},
		"a comment's end":     {file, "import /*\n*/ \"" + reader + "\"\n", true},
		"a raw string":        {file, "import `" + reader + "`\n", true},
		"a block in a line":   {file, "import (\"fmt\"; \"" + reader + "\")\n", true},
		"a name not in ASCII": {file, "import é \"" + reader + "\"\n", true},
		"after another file":  {"b.go", "import \"" + reader + "\"\n", true},
		"a string":            {file, "const s = `\nimport \"" + reader + "\"\n`\n", false},
		"a comment":           {file, "/*\nimport \"" + reader + "\"\n*/\n", false},
		"a file left out that doesn't parse": {
			"testdata/a.go", "import \"" + reader + "\" x\n", false,
		},
	} {
		got, err := Importers(t.Context(), tree.Files{
			engineModule:              engineModuleFile,
			"engine/reader/reader.go": "package reader\n",
			toolsModule:               toolsModuleFile,
			"tools/a.go":              "package tools\n\nconst s = \"" + reader + "\"\n",
			"tools/" + tc.file:        "package tools\n\n" + tc.source,
		}, reader)
		if err != nil || got["tools"] != tc.imports || len(got) > 1 {
			t.Errorf("%s: Importers = %v, %v, want tools %v", name, got, err, tc.imports)
		}
	}

	_, err := Importers(t.Context(), tree.Files{
		engineModule:  engineModuleFile,
		"engine/a.go": "package engine\n\nimport \"" + reader + "\" x\n",
	}, reader)
	if err == nil || !strings.Contains(err.Error(), "parse engine/a.go") {
		t.Errorf("Importers = %v, want the file that does not parse", err)
	}
}

// unreadable is a tree with a file that lists and matches, but cannot be read.
type unreadable struct {
	tree.Files

	file string
}

// Contents fails for the file.
func (u unreadable) Contents(ctx context.Context, name string) (string, error) {
	if name == u.file {
		return "", fs.ErrPermission
	}

	return u.Files.Contents(ctx, name)
}

// Importers fails when it could not read a file, one the go command leaves out too.
func TestImportersUnreadable(t *testing.T) {
	const file = "engine/testdata/a.go"

	files := tree.Files{
		engineModule: engineModuleFile,
		file:         "package a\n\nimport \"example.com/engine/reader\"\n",
	}

	_, err := Importers(t.Context(), unreadable{files, file}, "example.com/engine/reader")
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Importers = %v, want the error of reading the file", err)
	}
}

// Unrequired finds each module of the tree a module's files import and its
// go.mod does not require: by a blank import and in a test too, but not one it
// requires, one a string only quotes, its own, one from elsewhere, or one in a
// file the go command leaves out.
func TestUnrequired(t *testing.T) {
	files := tree.Files{
		"app/go.mod": "module example.com/app\n\nrequire example.com/known v0.0.0\n",
		"app/main.go": "package main\n\nimport (\n\t\"fmt\"\n\n" +
			"\t_ \"example.com/one\"\n\t_ \"example.com/two/inner\"\n" +
			"\t\"example.com/known\"\n\t\"example.com/app/own\"\n\t\"example.org/far\"\n)\n",
		"app/own/own_test.go": "package own\n\nimport \"example.com/tested\"\n",
		"app/quote.go":        "package main\n\nconst source = `\nimport \"example.com/quoted\"\n`\n",
		"app/testdata/x.go":   "package x\n\nimport \"example.com/quoted\"\n",
		"app/_old/x.go":       "package x\n\nimport \"example.com/quoted\"\n",
		"one/go.mod":          "module example.com/one\n",
		"two/go.mod":          "module example.com/two\n",
		"known/go.mod":        "module example.com/known\n",
		"tested/go.mod":       "module example.com/tested\n",
		"quoted/go.mod":       "module example.com/quoted\n",
	}

	got, err := Unrequired(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		"app": {"example.com/one", "example.com/tested", "example.com/two"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Unrequired = %v, want %v", got, want)
	}
}

func TestReaders(t *testing.T) {
	got, err := Readers(t.Context(), source, Function{Package: registry, Name: register})
	if err != nil {
		t.Fatal(err)
	}

	want := []Package{
		{ImportPath: "example.com/tools/named", Dir: "tools/named"},
		{ImportPath: "example.com/tools/outside", Dir: "tools/outside"},
		{ImportPath: "example.com/tools/plain", Dir: "tools/plain"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Readers = %+v, want %+v", got, want)
	}
}
