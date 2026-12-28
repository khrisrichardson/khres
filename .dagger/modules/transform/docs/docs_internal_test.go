// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"slices"
	"testing"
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

// No table is written by both generators that write in the same files.
func TestNames(t *testing.T) {
	for _, name := range others {
		if slices.Contains(Names(), name) {
			t.Errorf("both generators write %s", name)
		}
	}
}
