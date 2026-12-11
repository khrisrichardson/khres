// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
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
// capitalized; a file without a doc holds none, and a doc that does not open
// with the package's name and a verb fails.
func TestPackageDoc(t *testing.T) {
	const osvFile = "osv.go"
	const doc = "// Package osv finds the known vulnerabilities of package versions,\n" +
		"// e.g. Go modules. It batches its queries.\npackage osv\n"
	got, ok, err := packageDoc(osvFile, doc)
	if err != nil || !ok {
		t.Fatalf("packageDoc = %q, %v, %v", got, ok, err)
	}
	if want := "Finds the known vulnerabilities of package versions, e.g. Go modules"; got != want {
		t.Errorf("packageDoc = %q, want %q", got, want)
	}
	if _, ok, err := packageDoc("fix.go", "package osv\n"); ok || err != nil {
		t.Errorf("packageDoc of a file without a doc = %v, %v", ok, err)
	}
	if _, _, err := packageDoc(osvFile, "// Finds things.\npackage osv\n"); err == nil {
		t.Error("packageDoc accepted a doc that does not open with the package's name")
	}
	if _, _, err := packageDoc(osvFile, "// Package osv is a client.\npackage osv\n"); err == nil {
		t.Error("packageDoc accepted a doc that says what the package is, not what it does")
	}
}

// Each row links to its package from the README's directory.
func TestLibraryRows(t *testing.T) {
	got, err := libraryRows("toolchains/a/b", []libraryPackage{
		{dir: "toolchains/a/b/pkg/x", summary: "Reads `x.yaml`"},
		{dir: "toolchains/a/b/pkg/x/y", summary: "Writes y"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "| Package | What it does |\n| :--- | :--- |\n" +
		"| [`pkg/x`](pkg/x) | Reads `x.yaml` |\n" +
		"| [`pkg/x/y`](pkg/x/y) | Writes y |\n"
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
