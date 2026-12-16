// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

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

	if got := ProjectDir(project); got != "modules/o/r" {
		t.Errorf("ProjectDir = %q", got)
	}
}

func TestLocalModule(t *testing.T) {
	for source, want := range map[string]bool{
		"modules/o/r/cmd/tool":     true,
		".dagger/modules/mod":      true,
		"./m":                      true,
		"../m":                     true,
		"github.com/dagger/go-sdk": false,
	} {
		if got := LocalDaggerModule(source); got != want {
			t.Errorf("LocalDaggerModule(%q) = %v, want %v", source, got, want)
		}
	}
}

func TestWithin(t *testing.T) {
	const lab = "apps/web"
	for _, tt := range []struct {
		file, dir string
		want      bool
	}{
		{lab, lab, true},
		{lab + "/base", lab, true},
		{lab + "-two", lab, false},
		{"apps/other", lab, false},
		{"apps/other", ".", true},
	} {
		if got := Within(tt.file, tt.dir); got != tt.want {
			t.Errorf("Within(%q, %q) = %v, want %v", tt.file, tt.dir, got, tt.want)
		}
	}
}

// A generate, transform or validate directory is a role; a tool's is not.
func TestIsRole(t *testing.T) {
	for dir, want := range map[string]bool{
		"generate": true, "transform": true, "validate": true,
		"tool": false, "validates": false, "": false,
	} {
		if got := IsRole(dir); got != want {
			t.Errorf("IsRole(%q) = %v, want %v", dir, got, want)
		}
	}
}
