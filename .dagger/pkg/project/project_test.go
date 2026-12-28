// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package project_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/pkg/project"
)

// widget is the directory of the project the tests examine.
const widget = "modules/o/r"

func TestDirs(t *testing.T) {
	got := project.Dirs([]string{
		"modules/o/r/cmd", "modules/o/r/pkg", "modules/p/q/go.mod", ".dagger/modules/x",
	})
	if want := []string{widget, "modules/p/q"}; !slices.Equal(got, want) {
		t.Errorf("Dirs() = %q, want %q", got, want)
	}
}

func TestSections(t *testing.T) {
	for _, tt := range []struct {
		modules, function, library bool
		want                       []string
	}{
		{false, false, false, nil},
		{true, false, false, []string{project.ModulesSection, project.RunningSection}},
		{false, true, false, []string{project.RunningSection}},
		{false, false, true, []string{project.LibrarySection}},
		{true, true, true, []string{
			project.ModulesSection, project.LibrarySection, project.RunningSection,
		}},
	} {
		if got := project.Sections(tt.modules, tt.function, tt.library); !slices.Equal(got, tt.want) {
			t.Errorf("Sections(%v, %v, %v) = %q, want %q",
				tt.modules, tt.function, tt.library, got, tt.want)
		}
	}
}

// A library lists each package once, in order, wherever the project keeps it,
// but not its commands, its KRM function's types, its tests, nor packages under
// internal or testdata.
func TestLibrary(t *testing.T) {
	got := project.Library("p", []string{
		"p/pkg/b/b.go", "p/pkg/a/a.go", "p/pkg/a/doc.go", "p/pkg/a/a_test.go",
		"p/pkg/a/sub/s.go", "p/pkg/internal/i/i.go", "p/pkg/c/testdata/src/x/x.go",
		"p/pkg/t/only_test.go", "p/engine/e/e.go", "p/outcome/o.go", "p/cmd/c/main.go",
		"p/api/v1/types.go", "p/pkg/api/d.go", "p/pkg/cmd/f.go",
	})

	want := []string{
		"p/engine/e", "p/outcome", "p/pkg/a", "p/pkg/a/sub", "p/pkg/api", "p/pkg/b", "p/pkg/cmd",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Library = %q, want %q", got, want)
	}
}

func TestOf(t *testing.T) {
	const id = "o/r"
	for p, want := range map[string]string{
		project.Root + "/" + id + "/cmd/tool": id,
		project.Root + "/" + id:               id,
		project.Root + "/" + id + "/":         id,
		project.Root + "/o":                   "",
		".dagger/modules/mod":                 "",
		"apps/web":                            "",
	} {
		got, ok := project.Of(p)
		if got != want || ok != (want != "") {
			t.Errorf("Of(%q) = %q, %v, want %q", p, got, ok, want)
		}
	}

	if got := project.Dir(id); got != widget {
		t.Errorf("Dir = %q", got)
	}
}

// A project's modules are those in its directory, sorted; one in no project,
// such as the repository's own, is of none.
func TestModules(t *testing.T) {
	got := project.Modules(map[string]string{
		"b": "modules/o/r/cmd/b", "a": "modules/o/r/cmd/a", "c": "modules/p/q/cmd/c",
		"own": ".dagger/modules/own",
	})
	want := map[string][]string{widget: {"a", "b"}, "modules/p/q": {"c"}}

	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Modules() = %v, want %v", got, want)
	}
}
