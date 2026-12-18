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
