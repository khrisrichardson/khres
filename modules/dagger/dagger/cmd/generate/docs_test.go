// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/function"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// TestTable checks that a file's table lists the functions of the modules in
// its directory and below, and the root's those of every module, with the
// stale checks in one row.
func TestTable(t *testing.T) {
	modules := map[string]string{"a": "mods/a", "b": "mods/b/.dagger"}
	w := &listing{
		modules: modules,
		declarations: function.NewDeclarations(tree.Files{
			"mods/a/main.go": "package main\n\nfunc (*A) Lint() {}\n",
		}, modules),
	}
	marked := []function.Function{
		{Name: "a/lint", Summary: "Lint fails when a | b."},
		{Name: "b/write/stale"},
		{Name: "sdk/other", Summary: "other"},
	}

	const (
		head  = "| Check | What it does |"
		stale = "| `<generator>/stale` | Fails when the generator would change a committed file |"
	)

	for dir, want := range map[string][]string{
		".": {
			"<details><summary>3 checks</summary>", head,
			"| [`a/lint`](mods/a/main.go#L3) | Lint fails when a \\| b |", "| `sdk/other` | other |", stale,
		},
		"mods/a": {
			"<details><summary>1 checks</summary>", head,
			"| [`a/lint`](main.go#L3) | Lint fails when a \\| b |",
		},
		"mods/b": {"<details><summary>1 checks</summary>", head, stale},
	} {
		got, err := w.table(t.Context(), dir, checks, marked)
		if err != nil {
			t.Fatalf("table(%s): %v", dir, err)
		}

		var lines []string

		for line := range strings.Lines(got) {
			line = strings.Join(strings.Fields(line), " ")
			if line != "" && line != "</details>" && !strings.HasPrefix(line, "| :-") {
				lines = append(lines, line)
			}
		}

		if joined := strings.Join(want, "\n"); strings.Join(lines, "\n") != joined {
			t.Errorf("table(%s) =\n%s\nwant\n%s", dir, strings.Join(lines, "\n"), joined)
		}
	}

	_, err := w.table(t.Context(), "docs", checks, marked)
	if err == nil || !strings.Contains(err.Error(), "no module lies in docs") {
		t.Errorf("table(docs) = %v, want it refused", err)
	}
}
