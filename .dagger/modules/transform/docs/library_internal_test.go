// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
)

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
	got, err := libraryRows("modules/a/b", []libraryPackage{
		{dir: "modules/a/b/pkg/x", summary: "Inputs `x.yaml`", body: "It caches.\n", plainGo: true},
		{dir: "modules/a/b/pkg/x/y", summary: "Outputs y"},
	}, "\ngetting\n")
	if err != nil {
		t.Fatal(err)
	}

	want := "| Package | What it does | Plain Go |\n| :--- | :--- | :--- |\n" +
		"| [`pkg/x`](pkg/x) | Inputs `x.yaml` | yes |\n" +
		"| [`pkg/x/y`](pkg/x/y) | Outputs y | no |\n" +
		"\ngetting\n\n<details><summary>pkg/x</summary>\n\nIt caches.\n\n</details>\n"
	if got != want {
		t.Errorf("libraryRows =\n%s\nwant\n%s", got, want)
	}
}

// The command names the Go module, then each other module of the workspace that it requires,
// indirectly too, and none of elsewhere.
func TestGettingLibrary(t *testing.T) {
	const repository = "example.com/o/r/"

	one := module.GoModule{
		Path: "modules/a/b", Module: repository + "modules/a/b",
		Requires: []string{
			repository + "modules/e", "example.com/other", repository + "lib/d", repository + "modules/c",
		},
	}
	mods := []module.GoModule{
		one,
		{Path: "modules/c", Module: repository + "modules/c"},
		{Path: "lib/d", Module: repository + "lib/d"},
		{Path: "modules/e", Module: repository + "modules/e"},
		{Path: "modules/f", Module: repository + "modules/f"},
	}

	want := "<details><summary>go get modules/a/b</summary>\n\n```bash\n" +
		"# COMMIT is the one that a release's notes name.\nat=example.com/o/r/modules\n" +
		"go get \"$at/a/b@$COMMIT\" \\\n\t\"example.com/o/r/lib/d@$COMMIT\" \\\n" +
		"\t\"$at/c@$COMMIT\" \\\n\t\"$at/e@$COMMIT\"\n```\n\n</details>\n"
	if got := gettingLibrary(&one, mods); got != want {
		t.Errorf("gettingLibrary =\n%s\nwant\n%s", got, want)
	}
}

// Each Go module that holds a package is there once, and a package in none fails.
func TestGettingLibraries(t *testing.T) {
	a := module.GoModule{Path: "modules/x", Module: "example.com/modules/x"}
	b := module.GoModule{Path: "modules/x/z", Module: "example.com/modules/x/z"}
	mods := []module.GoModule{a, b}

	got, err := gettingLibraries(mods, []string{"modules/x/x", "modules/x/y", "modules/x/z"})
	if err != nil {
		t.Fatal(err)
	}

	if want := "\n" + gettingLibrary(&a, mods) + "\n" + gettingLibrary(&b, mods); got != want {
		t.Errorf("gettingLibraries =\n%s\nwant\n%s", got, want)
	}

	if got, err := gettingLibraries(mods, []string{"modules/c"}); err == nil {
		t.Errorf("gettingLibraries of a package in no Go module = %q, want an error", got)
	}
}

// A sentence ends at a period and a space, or at the end, but not after an
// abbreviation or inside a file name.
func TestFirstSentence(t *testing.T) {
	for in, want := range map[string]string{
		"Inputs values, e.g. a tag. More.":      "Inputs values, e.g. a tag",
		"A module for conform. dagger wrote it": "A module for conform",
		"Inputs env.yaml and go.mod.":           "Inputs env.yaml and go.mod",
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
	mods := []module.GoModule{{Path: "."}, {Path: "a"}, {Path: "a/b/pkg"}, {Path: "ab"}}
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
		"\t//talos:ports x@v1\n\t// a.go\n\nIt moves.\n")

	want := "Package port reads marks.\n\nA mark:\n\n" +
		"```text\n//talos:ports x@v1\n// a.go\n```\n\nIt moves.\n"
	if got != want {
		t.Errorf("docBody =\n%q\nwant\n%q", got, want)
	}
}
