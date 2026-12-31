// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// mainGo is a Go file of a main package.
const mainGo = "package main\n"

// Generators and files the tree tests use.
const (
	tablesGen = "docs/tables"
	tidyGen   = "go/tidy"
	seedGen   = "seed"
	besideGen = "beside"
	goSum     = "go.sum"
	notes     = "notes.txt"
)

// Check runs end to end over trees held in memory: no Dagger engine.
func TestCheckTree(t *testing.T) {
	t.Parallel()

	gens := Declarations{
		tablesGen: {Outputs: []model.Output{{
			Kind: model.Shared, Paths: []string{"**/README.md"}, Part: model.Regions(),
		}}},
		tidyGen: {Outputs: []model.Output{{
			Kind: model.Exclusive, Paths: []string{"**/go.sum"},
		}}},
		seedGen: {Outputs: []model.Output{{
			Kind: model.Shared, Paths: []string{"**/notes.txt"}, Part: model.Seed(),
		}}},
		besideGen: {Outputs: []model.Output{{
			Kind: model.Exclusive, Paths: []string{"main.go"}, Beside: "**/dagger.json",
		}}},
	}

	readme := func(table string) string {
		return "# m\n\nProse.\n\n<!-- BEGIN t -->\n" + table + "\n<!-- END t -->\n"
	}

	base := tree.Files{
		ownedReadme:        readme("| a |"),
		goSum:              "x v1\n",
		"mod/dagger.json":  "{}",
		"mod/main.go":      mainGo,
		"[ab]/dagger.json": "{}",
	}

	with := func(changes map[string]string) tree.Files {
		f := maps.Clone(base)

		for k, v := range changes {
			if v == "" {
				delete(f, k)
			} else {
				f[k] = v
			}
		}

		return f
	}

	tests := []struct {
		name, generator string
		to              tree.Files
		fails           string
	}{
		{
			name: "writes the file it owns whole", generator: tidyGen,
			to: with(map[string]string{goSum: "x v2\n"}),
		},
		{
			name: "writes beside a marker in a directory named as a pattern", generator: besideGen,
			to: with(map[string]string{"[ab]/main.go": mainGo}),
		},
		{
			name: "writes in the directory that pattern means", generator: besideGen,
			to: with(map[string]string{"a/main.go": mainGo}), fails: "does not declare: a/",
		},
		{
			name: "writes a file it does not declare", generator: tidyGen,
			to: with(map[string]string{"go.mod": "module m\n"}), fails: "does not declare: go.mod",
		},
		{
			name: "changes its region", generator: tablesGen,
			to: with(map[string]string{ownedReadme: readme("| b |")}),
		},
		{
			name: "changes prose outside its region", generator: tablesGen,
			to: with(map[string]string{
				ownedReadme: strings.Replace(readme("| a |"), "Prose", "Text", 1),
			}),
			fails: "outside what it owns",
		},
		{
			name: "seeds a missing file", generator: seedGen,
			to: with(map[string]string{notes: "hi\n"}),
		},
		{
			name: "rewrites a file it may only seed", generator: seedGen,
			to: with(map[string]string{notes: "hi\n"}), fails: "may only",
		},
		{
			name: "writes beside a marker", generator: besideGen,
			to: with(map[string]string{"mod/main.go": "package main\n\n"}),
		},
		{
			name: "writes away from any marker", generator: besideGen,
			to: with(map[string]string{"main.go": mainGo}), fails: "does not declare",
		},
		{name: "an unknown generator", generator: "nobody", to: base, fails: "declares no Files"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from := base
			if tt.name == "rewrites a file it may only seed" {
				from = with(map[string]string{notes: "old\n"})
			}

			err := gens.Check(t.Context(), tt.generator, tree.Diff{From: from, To: tt.to})
			switch {
			case tt.fails == "" && err != nil:
				t.Errorf("Check() = %v, want nil", err)
			case tt.fails != "" && (err == nil || !strings.Contains(err.Error(), tt.fails)):
				t.Errorf("Check() = %v, want an error containing %q", err, tt.fails)
			}
		})
	}
}

// Conflicts runs over a tree held in memory: two generators that each write a
// file whole conflict, and one writing whole beside one owning a region of
// another file does not.
func TestConflictsTree(t *testing.T) {
	t.Parallel()

	source := tree.Files{goSum: "x v1\n", ownedReadme: "# m\n"}
	whole := func(paths ...string) model.Files {
		return model.Files{
			Outputs: []model.Output{{Kind: model.Exclusive, Paths: paths}},
		}
	}

	same := Declarations{"a": whole(goSum), "b": whole("**/go.sum")}
	if err := joinedClaims(same.Conflicts(t.Context(), source)); err == nil {
		t.Error("Conflicts() of two whole writers of go.sum = nil, want an error")
	}

	apart := Declarations{"a": whole(goSum), "b": whole(ownedReadme)}
	if err := joinedClaims(apart.Conflicts(t.Context(), source)); err != nil {
		t.Errorf("Conflicts() of writers of different files = %v, want nil", err)
	}
}
