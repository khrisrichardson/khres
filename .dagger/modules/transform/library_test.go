// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// A library lists each package once, in order, but not its tests, nor
// packages under internal or testdata.
func TestLibraryDirs(t *testing.T) {
	got := libraryDirs([]string{
		"p/pkg/b/b.go", "p/pkg/a/a.go", "p/pkg/a/doc.go", "p/pkg/a/a_test.go",
		"p/pkg/a/sub/s.go", "p/pkg/internal/i/i.go", "p/pkg/c/testdata/src/x/x.go",
		"p/pkg/t/only_test.go",
	})

	want := []string{"p/pkg/a", "p/pkg/a/sub", "p/pkg/b"}
	if !slices.Equal(got, want) {
		t.Errorf("libraryDirs = %q, want %q", got, want)
	}
}

// A package's summary is the first sentence of its doc, without its opening,
// capitalized, and its body is the whole doc, in Markdown; a file without a
// doc holds none, and a doc that does not open with the package's name and a
// verb fails.
func TestPackageDoc(t *testing.T) {
	const (
		osvFile = "osv.go"
		doc     = "// Package osv finds the known vulnerabilities of package versions,\n" +
			"// e.g. Go modules. It batches its\n// queries.\n//\n// It imports nothing.\npackage osv\n"
	)

	got, body, ok, err := packageDoc(osvFile, doc)
	if err != nil || !ok {
		t.Fatalf("packageDoc = %q, %q, %v, %v", got, body, ok, err)
	}

	if want := "Finds the known vulnerabilities of package versions, e.g. Go modules"; got != want {
		t.Errorf("packageDoc = %q, want %q", got, want)
	}

	if want := "Package osv finds the known vulnerabilities of package versions, " +
		"e.g. Go modules. It batches its queries.\n\nIt imports nothing.\n"; body != want {
		t.Errorf("packageDoc body = %q, want %q", body, want)
	}

	const oneSentence = "// Package osv finds things.\npackage osv\n"
	if _, body, _, _ := packageDoc(osvFile, oneSentence); body != "" {
		t.Errorf("packageDoc body of a one-sentence doc = %q, want none", body)
	}

	if _, _, ok, err := packageDoc("fix.go", "package osv\n"); ok || err != nil {
		t.Errorf("packageDoc of a file without a doc = %v, %v", ok, err)
	}

	if _, _, _, err := packageDoc(osvFile, "// Finds things.\npackage osv\n"); err == nil {
		t.Error("packageDoc accepted a doc that does not open with the package's name")
	}

	if _, _, _, err := packageDoc(osvFile, "// Package osv is a client.\npackage osv\n"); err == nil {
		t.Error("packageDoc accepted a doc that says what the package is, not what it does")
	}
}

// Each row links to its package from the README's directory, and a package
// whose doc says more than its summary has that folded below the table.
func TestLibraryRows(t *testing.T) {
	got, err := libraryRows("toolchains/a/b", []libraryPackage{
		{dir: "toolchains/a/b/pkg/x", summary: "Reads `x.yaml`", body: "It caches.\n", plainGo: true},
		{dir: "toolchains/a/b/pkg/x/y", summary: "Writes y"},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := "| Package | What it does | Plain Go |\n| :--- | :--- | :--- |\n" +
		"| [`pkg/x`](pkg/x) | Reads `x.yaml` | yes |\n" +
		"| [`pkg/x/y`](pkg/x/y) | Writes y | no |\n" +
		"\n<details><summary>pkg/x</summary>\n\nIt caches.\n\n</details>\n"
	if got != want {
		t.Errorf("libraryRows =\n%s\nwant\n%s", got, want)
	}
}

// The Library section goes before the Running it heading, or at the end.
func TestWithLibrarySection(t *testing.T) {
	const prose, running = "# p\n\nProse.\n\n", "## Running it\n\nRun.\n"

	section := "## Library\n\n" + libraryBegin + "\n" + libraryEnd + "\n"
	for in, want := range map[string]string{
		prose + running:   prose + section + "\n" + running,
		"# p\n\nProse.\n": prose + section,
	} {
		if got := withLibrarySection(in); got != want {
			t.Errorf("withLibrarySection(%q) = %q, want %q", in, got, want)
		}
	}
}

// A sentence ends at a period and a space, or at the end, but not after an
// abbreviation or inside a file name.
func TestFirstSentence(t *testing.T) {
	for in, want := range map[string]string{
		"Reads values, e.g. a tag. More.":       "Reads values, e.g. a tag",
		"A module for conform. dagger wrote it": "A module for conform",
		"Reads env.yaml and go.mod.":            "Reads env.yaml and go.mod",
		"No period":                             "No period",
		"Lists them (i.e. all). Then more.":     "Lists them (i.e. all)",
	} {
		if got := firstSentence(in); got != want {
			t.Errorf("firstSentence(%q) = %q, want %q", in, got, want)
		}
	}
}

// A package's module is the innermost whose directory holds it, the root's
// when no other does.
func TestModuleOf(t *testing.T) {
	mods := []workspace.GoModule{{Path: "."}, {Path: "a"}, {Path: "a/b/pkg"}, {Path: "ab"}}
	for dir, want := range map[string]string{
		"a/b/pkg/x": "a/b/pkg", "a/b/c": "a", "ab/x": "ab", "c": ".", "a": "a",
	} {
		if m, ok := moduleOf(mods, dir); !ok || m.Path != want {
			t.Errorf("moduleOf(%q) = %q, %v; want %q", dir, m.Path, ok, want)
		}
	}
}

func TestDocBodyFencesCode(t *testing.T) {
	got := docBody("Package port reads marks.\n\nA mark:\n\n" +
		"\t//khres:ports x@v1\n\t// a.go\n\nIt moves.\n")

	want := "Package port reads marks.\n\nA mark:\n\n" +
		"```text\n//khres:ports x@v1\n// a.go\n```\n\nIt moves.\n"
	if got != want {
		t.Errorf("docBody =\n%q\nwant\n%q", got, want)
	}
}
