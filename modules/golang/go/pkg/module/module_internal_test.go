// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// checkGoMod is the go.mod of a Dagger module named check.
const checkGoMod = "module check\n"

// libGoMod is the go.mod of a module named lib.
const libGoMod = "module lib\n"

// The directories of the Go modules the tests find: app replaces lib with a
// directory of the workspace.
const (
	app = "app"
	lib = "lib"
)

// mainPackage is a Go file of a main package, and libPackage one of lib.
const (
	mainPackage = "package main\n"
	libPackage  = "package lib\n"
)

// The test files of app and lib, below the module's directory.
const (
	mainTest = "/main_test.go"
	libTest  = "/lib_test.go"
)

// modules is the workspace the tests find in: app, which embeds a file and
// replaces lib, and lib.
var modules = tree.Files{
	app + "/go.mod":    "module app\n\nreplace lib => ../lib\n",
	app + "/main.go":   "package main\n\n//go:embed env.yaml\nvar env string\n",
	app + "/env.yaml":  "name: env\n",
	app + mainTest:     mainPackage,
	lib + "/go.mod":    libGoMod,
	lib + "/lib.go":    libPackage,
	lib + libTest:      libPackage,
	lib + "/data.json": "{}\n",
}

// libMod is what every module that replaces lib reads of it.
var libMod = []string{lib + "/go.mod", lib + "/go.sum"}

// libPackages are what loading lib's packages reads.
var libPackages = []string{lib + "/**/*.go", lib + "/**/go.mod", lib + "/**/go.sum"}

// appPackages are what loading app's packages reads: its own, with what it
// embeds, and the go.mod of lib, which it replaces and imports nothing of.
var appPackages = slices.Concat([]string{
	app + "/**/*.go", app + "/**/go.mod", app + "/**/go.sum", app + "/env.yaml", app + "/env.yaml/**",
}, libMod)

// Each module's packages are its own, what it embeds, and those it imports of each
// module its replaces reach.
func TestPackages(t *testing.T) {
	got, err := PackagesIn(t.Context(), modules)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{app: sorted(appPackages), lib: libPackages}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("packages = %q, want %q", got, want)
	}
}

// nested is a workspace with a Go module that holds a Dagger module of its own.
var nested = tree.Files{
	"dagger.toml":        "[modules.check]\nsource = \"app/check\"\n",
	app + "/go.mod":      "module app\n",
	app + "/main.go":     mainPackage,
	app + mainTest:       mainPackage,
	"app/check/go.mod":   checkGoMod,
	"app/check/check.go": mainPackage,
	app + "/add.s":       "",
}

// A check finds its item again in the files its collection holds alone, so it
// finds there what the whole workspace gives: here, app's own files, and none
// of the Dagger module inside it.
func TestItemsFoundInWhatTheCollectionHolds(t *testing.T) {
	for _, kind := range []string{Packages, Tests} {
		d, err := discovery.Collection(kind)
		if err != nil {
			t.Fatal(err)
		}

		whole, _, err := discovery.Resolve(t.Context(), model.Files{Inputs: d.Within},
			func(model.Files) tree.Tree { return nested })
		if err != nil {
			t.Fatal(err)
		}

		files, err := nested.Matching(t.Context(), whole.Inputs)
		if err != nil {
			t.Fatal(err)
		}

		held := tree.Files{}
		for _, f := range files {
			held[f] = nested[f]
		}

		want, err := d.Items(t.Context(), nested)
		if err != nil {
			t.Fatal(err)
		}

		got, err := d.Items(t.Context(), held)
		if err != nil || !maps.EqualFunc(got, want, slices.Equal) {
			t.Errorf("%s in what it holds = %q, %v; want %q", kind, got, err, want)
		}
	}
}

// Each module's tests read its packages and every file of its own module.
func TestTests(t *testing.T) {
	got, err := tests(t.Context(), modules)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		app: sorted(append(slices.Clone(appPackages), app+"/**")),
		lib: sorted(append(slices.Clone(libPackages), lib+"/**")),
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("tests = %q, want %q", got, want)
	}
}

// A module is tested when go test ./... in it has a test file to read: not one
// of a module nested in it, nor one Go ignores.
func TestTestsOfModulesWithTests(t *testing.T) {
	for file, want := range map[string][]string{
		"a_test.go":                 {"."},
		"pkg/a_test.go":             {"."},
		"nested/a_test.go":          {"nested"},
		"nested/pkg/deep/a_test.go": {"nested"},
		"testdata/m/a_test.go":      {"testdata/m"},
		"a.go":                      nil,
		"_a_test.go":                nil,
		".a_test.go":                nil,
		"testdata/a_test.go":        nil,
		"nested/testdata/a_test.go": nil,
		"vendor/x/a_test.go":        nil,
		"_old/a_test.go":            nil,
		".old/pkg/a_test.go":        nil,
	} {
		got, err := tests(t.Context(), tree.Files{
			"go.mod": "module root\n", "nested/go.mod": "module nested\n",
			"testdata/m/go.mod": "module m\n", file: "package a\n",
		})
		if err != nil {
			t.Fatal(err)
		}

		if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, want) {
			t.Errorf("modules tested with %s = %q, want %q", file, keys, want)
		}
	}
}

// Importing the package registers both collections, which the engine then
// finds by their names.
func TestRegistered(t *testing.T) {
	for _, kind := range []string{Packages, Tests} {
		d, err := discovery.Collection(kind)
		if err != nil {
			t.Fatal(err)
		}

		if d.Items == nil || d.Find == nil {
			t.Errorf("collection %s has no Items or no Find", kind)
		}
	}
}

// Importing the package registers the stand-ins for the files Go packages
// embed and every file of the Go modules, which the engine then finds.
func TestStandInsRegistered(t *testing.T) {
	got, err := discovery.Discover(t.Context(), modules, []string{Embeds, Files})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		Embeds: {app + "/env.yaml", app + "/env.yaml/**"},
		Files:  {app + "/**", lib + "/**"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Discover = %q, want %q", got, want)
	}
}

func TestReached(t *testing.T) {
	by := func(dirs ...string) []replacement {
		out := make([]replacement, 0, len(dirs))
		for _, dir := range dirs {
			out = append(out, replacement{module: "example.com/" + dir, dir: dir})
		}

		return out
	}
	replaces := map[string][]replacement{
		"a": by(lib, "b"),
		"b": by(lib),
		lib: by("base"),
		"c": nil,
	}

	if got, want := reached("a", replaces), by("b", "base", lib); !slices.Equal(got, want) {
		t.Errorf("reached(a) = %v, want %v", got, want)
	}

	if got, want := reached("c", replaces), by(); !slices.Equal(got, want) {
		t.Errorf("reached(c) = %v, want %v", got, want)
	}

	cyclic := map[string][]replacement{"x": by("y"), "y": by("x")}
	if got, want := reached("x", cyclic), by("x", "y"); !slices.Equal(got, want) {
		t.Errorf("reached(x) = %v, want %v", got, want)
	}
}

// A module reads the packages of a library that its own packages and tests import, directly or
// through others, with what those embed, and none that only the library's tests import.
func TestPackagesImported(t *testing.T) {
	const library = "lib/core"

	source := tree.Files{
		app + "/go.mod":        "module example.com/app\n\nreplace example.com/lib => ../lib\n",
		app + "/main.go":       "package main\n\nimport \"example.com/lib/core\"\n",
		app + "/deep/d.go":     "package deep\n\nimport named `example.com/lib/raw`\n",
		app + mainTest:         "package main\n\nimport _ \"example.com/lib/testing\"\n",
		app + "/none.go":       "package main\n\nimport \"example.com/library\"\n",
		app + "/check/go.mod":  checkGoMod,
		app + "/check/main.go": "package main\n\nimport \"example.com/lib/checked\"\n",

		lib + "/go.mod":        "module example.com/lib\n\nreplace example.com/base => ../base\n",
		lib + "/lib.go":        libPackage,
		library + "/core.go":   "package core\n\n//go:embed core.txt\nvar text string\n",
		library + "/more.go":   "//go:build plan9\n\npackage core\n\nimport \"example.com/base\"\n",
		library + "/core.txt":  "",
		library + "/c_test.go": "package core\n\nimport \"example.com/lib/fixtures\"\n",
		"lib/raw/raw.go":       "package raw\n",
		"lib/testing/t.go":     "package testing\n",
		"lib/fixtures/f.go":    "package fixtures\n",
		"lib/checked/c.go":     "package checked\n",
		"lib/unused/u.go":      "package unused\n\nimport \"example.com/lib/core\"\n",

		"base/go.mod":      "module example.com/base\n",
		"base/base.go":     "package base\n",
		"base/other/o.go":  "package other\n",
		"library/go.mod":   "module example.com/library\n",
		"library/found.go": "package library\n",
	}

	got, err := PackagesIn(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	want := sorted(slices.Concat(libMod, []string{
		app + "/**/*.go", app + "/**/go.mod", app + "/**/go.sum",
		library + "/*.go", library + "/core.txt", library + "/core.txt/**", "lib/raw/*.go",
		"lib/testing/*.go", "base/go.mod", "base/go.sum", "base/*.go",
	}))
	if !slices.Equal(got[app], want) {
		t.Errorf("packages = %q, want %q", got[app], want)
	}

	// An import that a change adds, of a package it adds too, brings the package in.
	source[app+"/none.go"] = "package main\n\nimport \"example.com/lib/fresh\"\n"
	source["lib/fresh/f.go"] = "package fresh\n"

	if got, err = PackagesIn(t.Context(), source); err != nil ||
		!slices.Contains(got[app], "lib/fresh/*.go") {
		t.Errorf("packages after the import = %q, %v; want lib/fresh among them", got[app], err)
	}
}

// sorted returns patterns sorted.
func sorted(patterns []string) []string {
	return slices.Sorted(slices.Values(patterns))
}

// A module in a directory whose path means another as a pattern, and the one it
// replaces in such a directory, are read, and the others are not: whole by its
// tests, and with a Dagger module below it too.
func TestItemsNamedAsPatterns(t *testing.T) {
	source := tree.Files{
		"[ab]/go.mod":         "module app\n\nreplace lib => \"../[lib]\"\n",
		"[ab]/main.go":        "package main\n\nimport \"lib\"\n\n//go:embed env.yaml\nvar env string\n",
		"[ab]/env.yaml":       "",
		"[ab]/add.s":          "",
		"[ab]" + mainTest:     mainPackage,
		"[lib]/go.mod":        libGoMod,
		"[lib]/lib.go":        libPackage,
		"a/go.mod":            "module a\n",
		"a/main.go":           mainPackage,
		"a/env.yaml":          "",
		"a/add.s":             "",
		"l/go.mod":            "module l\n",
		"l/lib.go":            libPackage,
		"[ab]/check/go.mod":   checkGoMod,
		"[ab]/check/check.go": mainPackage,
	}
	want := []string{
		"[ab]/add.s", "[ab]/env.yaml", "[ab]/go.mod", "[ab]/main.go", "[ab]/main_test.go",
		"[lib]/go.mod", "[lib]/lib.go",
	}
	checked := []string{"[ab]/check/check.go", "[ab]/check/go.mod"}

	for name, tc := range map[string]struct {
		items func(context.Context, tree.Tree) (map[string][]string, error)
		// config is dagger.toml's.
		config string
		want   []string
	}{
		"packages": {PackagesIn, "", sorted(slices.Concat(want, checked))},
		"tests":    {tests, "", sorted(slices.Concat(want, checked))},
		"packages above a Dagger module": {
			PackagesIn, "[modules.check]\nsource = \"[ab]/check\"\n", want,
		},
	} {
		source["dagger.toml"] = tc.config

		got, err := tc.items(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}

		read, err := source.Matching(t.Context(), got["[ab]"])
		if err != nil || !slices.Equal(read, tc.want) {
			t.Errorf("%s: it reads %q, %v; want %q", name, read, err, tc.want)
		}
	}
}
