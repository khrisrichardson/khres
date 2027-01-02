// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A module that none requires is a library when it has a package that another repository can
// import and no program that a build includes.
func TestRead(t *testing.T) {
	t.Parallel()

	const (
		one     = "package one\n"
		program = "// Command a runs.\npackage main\n\nfunc main() {}\n"
	)

	for _, tt := range []struct {
		name, module string
		files        tree.Files
		library      bool
		importable   int
	}{
		{"a library", "example.com/a", tree.Files{"one.go": one}, true, 0},
		{"a program", "example.com/a", tree.Files{"main.go": program}, false, 0},
		{"a library with a program", "example.com/a", tree.Files{
			"one.go": one, "cmd/a/main.go": program, "two/two.go": "package two\n",
		}, false, 2},
		{"a library with a generator that no build includes", "example.com/a", tree.Files{
			"one.go": one, "gen.go": "//go:build ignore\n\n" + program,
		}, true, 0},
		{"a library with a program for one platform", "example.com/a", tree.Files{
			"one.go": one, "cmd/a/main_windows.go": program,
		}, false, 1},
		{"a library whose tests have a program", "example.com/a", tree.Files{
			"one.go": one, "testdata/main.go": program, "_old/main.go": program,
		}, true, 0},
		{"tests alone", "example.com/a", tree.Files{"one_test.go": one}, false, 0},
		{"internal packages alone", "example.com/a", tree.Files{"internal/one.go": one}, false, 0},
		{"a module inside another's internal", "example.com/a/internal/b",
			tree.Files{"one.go": one}, false, 0},
		{"a module that go get can't fetch", "dagger/a", tree.Files{"one.go": one}, false, 0},
		{"a package clause in a string", "example.com/a", tree.Files{
			"one.go": one + "\nconst planted = `\n" + program + "`\n",
		}, true, 0},
		{"no Go file", "example.com/a", nil, false, 0},
	} {
		for _, dir := range []string{".", "a/[b]"} {
			at := func(file string) string { return strings.TrimPrefix(dir+"/"+file, "./") }

			files := tree.Files{at("go.mod"): "module " + tt.module + "\n"}
			for file, contents := range tt.files {
				files[at(file)] = contents
			}

			r, err := directive.Read(t.Context(), files, map[string][]byte{
				dir: []byte(files[at("go.mod")]),
			})
			if err != nil {
				t.Fatalf("Read of %s: %v", tt.name, err)
			}

			found, err := r.Libraries()
			if err != nil || slices.Equal(found, []string{dir}) != tt.library {
				t.Errorf("Libraries with %s in %s = %v, %v; want %t", tt.name, dir, found, err, tt.library)
			}

			want := map[string]int{}
			if tt.importable > 0 {
				want[dir] = tt.importable
			}

			if !maps.Equal(r.Programs, want) {
				t.Errorf("Programs with %s = %v, want %v", tt.name, r.Programs, want)
			}
		}
	}
}

// A module inside another is judged by its own files, and one that another requires is a
// library whatever it has.
func TestRead_Nested(t *testing.T) {
	t.Parallel()

	files := tree.Files{
		"go.mod":      "module example.com/a\n\nrequire example.com/a/c v0.0.0\n",
		"a.go":        "package a\n",
		"b/go.mod":    "module example.com/a/b\n",
		"b/b/main.go": "package main\n",
		"c/go.mod":    "module example.com/a/c\n",
		"c/main.go":   "package main\n",
	}

	mods := map[string][]byte{}
	for dir, file := range map[string]string{".": "go.mod", "b": "b/go.mod", "c": "c/go.mod"} {
		mods[dir] = []byte(files[file])
	}

	r, err := directive.Read(t.Context(), files, mods)
	if err != nil {
		t.Fatal(err)
	}

	got, err := r.Libraries()
	if want := []string{".", "c"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Libraries = %v, %v; want %v", got, err, want)
	}

	if _, err := directive.Read(t.Context(), files, map[string][]byte{".": []byte("module")}); err == nil {
		t.Error("Read of a go.mod that does not parse = nil error, want one")
	}
}
