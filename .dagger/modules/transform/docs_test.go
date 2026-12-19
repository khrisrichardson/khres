// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
)

// A collapsed table is folded in a <details> element under its summary, and
// its rows are those under its header.
func TestCollapse(t *testing.T) {
	table := "| A | B |\n| :--- | :--- |\n| 1 | 2 |\n| 3 | 4 |\n"
	if got := rows(table); got != 2 {
		t.Errorf("rows() = %d, want 2", got)
	}

	want := "<details><summary>2 checks</summary>\n\n" + table + "\n</details>\n"
	if got := collapse(table, "2 checks"); got != want {
		t.Errorf("collapse() = %q, want %q", got, want)
	}
}

// A project holds, besides its modules and its KRM function, the packages of
// its library, but not those of tests, internal directories or testdata, and
// its plain commands, but not a module, one that holds a module, nor its KRM
// function.
func TestPlainParts(t *testing.T) {
	const project = "modules/o/r"

	goFiles := []string{
		project + "/pkg/a/a.go",
		project + "/pkg/a/a_test.go",
		project + "/pkg/b/internal/c/c.go",
		project + "/pkg/b/testdata/d.go",
		"modules/o/other/pkg/e/e.go",
	}
	mains := []string{
		project + "/cmd/module/main.go",
		project + "/cmd/held/main.go",
		project + "/cmd/plain/main.go",
		project + "/cmd/transform/main.go",
		"modules/o/other/cmd/plain/main.go",
	}
	modules := map[string]string{
		"module": project + "/cmd/module",
		"held":   project + "/cmd/held/.dagger",
	}

	want := []string{project + "/pkg/a", project + "/cmd/plain"}

	got := plainParts(project, goFiles, mains, modules, project+"/cmd/transform")
	if !slices.Equal(got, want) {
		t.Errorf("plainParts() = %q, want %q", got, want)
	}

	want = []string{project + "/pkg/a", project + "/cmd/plain", project + "/cmd/transform"}
	if got := plainParts(project, goFiles, mains, modules, ""); !slices.Equal(got, want) {
		t.Errorf("plainParts() without a KRM function = %q, want %q", got, want)
	}
}

// TestWithSkipped checks that a module's tables list what the workspace skips:
// a skipped check among the checks, in order, a skipped generator among the
// generators and its stale check among the checks, and no row for a skipped
// path below a function.
func TestWithSkipped(t *testing.T) {
	listed := []entry{{name: "a-validate/lint", summary: "Lint fails."}}
	skipped := []skip.Function{
		{
			Module: "b-validate", Name: "clusters", Action: checkDirective,
			Description: "Clusters fails when a cluster breaks.\n\nMore.",
		},
		{
			Module: "b-transform", Name: "render", Action: generateDirective,
			Description: "Render writes.",
		},
		{
			Module: "b-validate", Name: "clusters/one", Action: checkDirective,
			Description: "Clusters fails.",
		},
	}

	got := withSkipped(listed, skipped, checkDirective)
	want := []entry{
		{name: "a-validate/lint", summary: "Lint fails."},
		{name: "b-transform/render/stale"},
		{name: "b-validate/clusters", summary: "Clusters fails when a cluster breaks."},
	}

	if !slices.Equal(got, want) {
		t.Errorf("withSkipped(checks) = %v, want %v", got, want)
	}

	if got := withSkipped(nil, skipped, generateDirective); len(got) != 1 ||
		got[0].name != "b-transform/render" {
		t.Errorf("withSkipped(generators) = %v, want b-transform/render alone", got)
	}
}
