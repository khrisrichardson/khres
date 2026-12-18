// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestMisplaced(t *testing.T) {
	got := misplaced(map[string]string{
		"tool":       "modules/o/r/cmd/tool",
		"function":   "modules/o/r/cmd/transform/.dagger",
		"transform":  ".dagger/modules/transform",
		"stray":      "modules/o/r/tool",
		"elsewhere":  "apps/web",
		"too-nested": ".dagger/modules/a/b",
	})

	const places = " lies at neither modules/<owner>/<repo>/cmd/<name> nor .dagger/modules/<name>"

	want := []string{
		".dagger/modules/a/b: module too-nested" + places,
		"apps/web: module elsewhere" + places,
		"modules/o/r/tool: module stray" + places,
	}

	if !slices.Equal(got, want) {
		t.Errorf("misplaced() = %q, want %q", got, want)
	}
}

func TestProjectsOf(t *testing.T) {
	got := projectsOf([]string{
		"modules/o/r/cmd", "modules/o/r/pkg", "modules/p/q/go.mod", ".dagger/modules/x",
	})
	if want := []string{"modules/o/r", "modules/p/q"}; !slices.Equal(got, want) {
		t.Errorf("projectsOf() = %q, want %q", got, want)
	}
}

func TestSectionsOf(t *testing.T) {
	for _, tt := range []struct {
		modules, function, library bool
		want                       []string
	}{
		{false, false, false, nil},
		{true, false, false, []string{modulesSection, runningSection}},
		{false, true, false, []string{runningSection}},
		{false, false, true, []string{librarySection}},
		{true, true, true, []string{modulesSection, librarySection, runningSection}},
	} {
		if got := sectionsOf(tt.modules, tt.function, tt.library); !slices.Equal(got, tt.want) {
			t.Errorf("sectionsOf(%v, %v, %v) = %q, want %q",
				tt.modules, tt.function, tt.library, got, tt.want)
		}
	}
}

func TestMissingSections(t *testing.T) {
	const file = "modules/o/r/README.md"

	readme := "# o/r\n\n<!-- BEGIN modules -->\n<!-- END modules -->\n\n<!-- BEGIN running -->\n"

	got := missingSections(file, readme, []string{modulesSection, runningSection})
	want := []string{
		file + ": no running section; add <!-- BEGIN running --> and <!-- END running --> where it goes",
	}

	if !slices.Equal(got, want) {
		t.Errorf("missingSections() = %q, want %q", got, want)
	}
}
