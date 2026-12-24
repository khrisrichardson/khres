// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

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

// TestRegions checks that Docs claims the regions of the tables it writes, and
// that dagger-generate/docs, which writes the others, claims none of them.
func TestRegions(t *testing.T) {
	names := slices.Sorted(maps.Keys((&tables{}).specs()))
	if want := declaration.Regions(names...); docsFiles.Outputs[0].Part.String() != want.String() {
		t.Errorf("Docs claims %s, want %s", docsFiles.Outputs[0].Part, want)
	}

	for _, name := range daggers {
		if slices.Contains(names, name) {
			t.Errorf("both generators write %s", name)
		}
	}
}
