// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package attributes_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/transform/attributes"
)

// mainPackage is a Go file of a main package that holds nothing else.
const mainPackage = "package main\n"

// attributesHead is the hand-kept head of the fixture's .gitattributes.
const attributesHead = "# Generated files.\n\n**/go.mod merge=generated\n\n"

// attributesTree is a workspace with a module whose lock a generator writes
// beside its env.yaml, a tool module that marks its own files, a go.sum
// go mod tidy writes, a README a generator owns regions of, a dagger.toml a
// generator owns keys of, and a hand-written file a generator only seeds,
// every file of which a formatter lays out.
func attributesTree(attrs string) tree.Files {
	return tree.Files{
		declaration.Attributes:        attrs,
		"dagger.lock":                 "{}\n",
		"modules/a/cmd/a/env.yaml":    "pins: {}\n",
		"modules/a/cmd/a/lock.gen.go": mainPackage,
		"modules/a/cmd/a/go.sum":      "\n",
		"modules/a/cmd/a/apk.lock":    "{}\n",
		"modules/t/cmd/t/tool.yaml":   "name: t\n",
		"modules/t/cmd/t/main.go":     mainPackage,
		"modules/t/cmd/t/hand.go":     mainPackage,
		"README.md":                   "# t\n\n<!-- BEGIN modules -->\n<!-- END modules -->\n",
		declaration.Config:            "[modules.a]\nsource = \"modules/a/cmd/a\"\n",
	}
}

// attributesGenerators are the fixture's generators.
func attributesGenerators() ownership.Declarations {
	return ownership.Declarations{
		"lock/update": {Outputs: []declaration.Output{
			{Kind: declaration.Exclusive, Paths: []string{"dagger.lock"}},
		}},
		"pins/pins": {Outputs: []declaration.Output{{
			Kind: declaration.Exclusive, Beside: "**/env.yaml", Paths: []string{"lock.gen.go"},
		}}},
		"a/wolfi-lock": model.Files(declaration.Files{Outputs: []declaration.Output{{
			Kind: declaration.Exclusive, InModule: true, Paths: []string{"apk.lock"},
		}}}.InDir("modules/a/cmd/a")),
		"tools/tools": {Outputs: []declaration.Output{{
			Kind: declaration.Exclusive, Beside: "**/tool.yaml",
			Paths: []string{declaration.Attributes, "main.go"},
		}}},
		"go/tidy": {Outputs: []declaration.Output{{
			Kind: declaration.Shared, Paths: []string{"**/go.sum"}, Part: module.Tidy(),
		}}},
		"dagger/config": {Outputs: []declaration.Output{{
			Kind: declaration.Shared, Paths: []string{declaration.Config},
			Part: declaration.TOMLKeys("modules.*.source"),
		}}},
		"docs/docs": {Outputs: []declaration.Output{{
			Kind: declaration.Shared, Paths: []string{"**/README.md"}, Part: declaration.Regions(),
		}}},
		"format/format": {Outputs: []declaration.Output{{
			Kind: declaration.Shared, Paths: declaration.AllFiles, Part: declaration.Layout(),
		}}},
		"tools/seed": {Outputs: []declaration.Output{{
			Kind: declaration.Shared, Paths: []string{"**/hand.go"}, Part: declaration.Seed(),
		}}},
	}
}

// edited returns what Edits writes in a workspace whose .gitattributes is attrs,
// by the fixture's generators, and fails t when it writes anything else.
func edited(t *testing.T, attrs string) (string, error) {
	t.Helper()

	edits, err := attributes.Edits(t.Context(), attributesTree(attrs), attributesGenerators())
	if err != nil {
		return "", err
	}

	if len(edits) != 1 || edits[0].Path != declaration.Attributes || edits[0].Removed {
		t.Fatalf("Edits = %v, want %s alone written", edits, declaration.Attributes)
	}

	return edits[0].Contents, nil
}

// The region marks each file an Exclusive output names, under its generator,
// from a stale region, and leaves the hand-kept entries as they are.
func TestEdits(t *testing.T) {
	stale := attributesHead + "go.sum linguist-generated\n" +
		"# BEGIN generated\n**/dagger.gen.go linguist-generated=true\n# END generated\n"

	got, err := edited(t, stale)
	if err != nil {
		t.Fatal(err)
	}

	want := attributesHead + "go.sum linguist-generated\n" + `# BEGIN generated
# a/wolfi-lock
modules/a/cmd/a/apk.lock linguist-generated=true merge=generated

# lock/update
/dagger.lock linguist-generated=true merge=generated

# pins/pins
modules/a/cmd/a/lock.gen.go linguist-generated=true merge=generated
# END generated
`
	if got != want {
		t.Errorf("Edits writes\n%s\nwant\n%s", got, want)
	}

	again, err := edited(t, got)
	if err != nil || again != got {
		t.Errorf("Edits changed its own region: %v\n%s", err, again)
	}
}

// An entry kept by hand that marks a file no generator writes whole, such as a
// README whose regions alone a generator owns or a dagger.toml whose keys alone
// one does, or marks none, is reported by its pattern, as is a .gitattributes
// with no region, or none at all.
func TestEditsReportsHandEntries(t *testing.T) {
	hand := []string{"modules/t/cmd/t/hand.go", "/README.md", "/dagger.toml", "nothing.json"}
	for _, entry := range hand {
		attrs := attributesHead + entry + " linguist-generated\n" +
			"# BEGIN generated\n# END generated\n"

		_, err := edited(t, attrs)
		if err == nil || !strings.Contains(err.Error(), strings.TrimPrefix(entry, "/")) {
			t.Errorf("Edits kept the entry %s no generator declares: %v", entry, err)
		}
	}

	if _, err := edited(t, attributesHead); err == nil {
		t.Error("Edits wrote a .gitattributes with no region")
	}

	files := attributesTree("")
	delete(files, declaration.Attributes)

	if edits, err := attributes.Edits(t.Context(), files, attributesGenerators()); err == nil {
		t.Errorf("Edits = %v with no .gitattributes, want an error", edits)
	}
}
