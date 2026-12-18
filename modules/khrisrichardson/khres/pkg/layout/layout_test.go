// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package layout

import "testing"

func TestProject(t *testing.T) {
	const project = "o/r"
	for p, want := range map[string]string{
		"modules/o/r/cmd/tool": project,
		"modules/o/r":          project,
		"modules/o/r/":         project,
		"modules/o":            "",
		".dagger/modules/mod":  "",
		"apps/web":             "",
	} {
		got, ok := Project(p)
		if got != want || ok != (want != "") {
			t.Errorf("Project(%q) = %q, %v, want %q", p, got, ok, want)
		}
	}

	if got := Dir(project); got != "modules/o/r" {
		t.Errorf("Dir = %q", got)
	}
}

// A module lies at modules/<owner>/<repo>/cmd/<name>, or in a .dagger
// directory there; anywhere else is misplaced.
func TestPlaced(t *testing.T) {
	for dir, want := range map[string]bool{
		"modules/o/r/cmd/tool":              true,
		"modules/o/r/cmd/transform/.dagger": true,
		"modules/o/r/tool":                  false,
		"modules/o/r/cmd/tool/sub":          false,
		"modules/o/r/cmd/tool/.git":         false,
		".dagger/modules/transform":         false,
		"apps/web":                          false,
	} {
		if got := Placed(dir); got != want {
			t.Errorf("Placed(%q) = %v, want %v", dir, got, want)
		}
	}
}
