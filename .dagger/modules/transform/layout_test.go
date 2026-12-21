// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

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
	want := []finding{{
		file, "readme-lacks-section",
		"no running section; add <!-- BEGIN running --> and <!-- END running --> where it goes",
	}}

	if !slices.Equal(got, want) {
		t.Errorf("missingSections() = %q, want %q", got, want)
	}
}

func TestProject(t *testing.T) {
	const project = "o/r"
	for p, want := range map[string]string{
		modulesDir + "/" + project + "/cmd/tool": project,
		modulesDir + "/" + project:               project,
		modulesDir + "/" + project + "/":         project,
		modulesDir + "/o":                        "",
		".dagger/modules/mod":                    "",
		"apps/web":                               "",
	} {
		got, ok := projectOf(p)
		if got != want || ok != (want != "") {
			t.Errorf("projectOf(%q) = %q, %v, want %q", p, got, ok, want)
		}
	}

	if got := projectDir(project); got != "modules/o/r" {
		t.Errorf("projectDir = %q", got)
	}
}
