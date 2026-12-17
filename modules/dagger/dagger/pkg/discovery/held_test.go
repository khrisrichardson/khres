// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// A stand-in whose Discovery has Holds is held by part, and no other is.
func TestHolding(t *testing.T) {
	withMarked(t)

	if !holding(marked) {
		t.Errorf("%s is not held by part", marked)
	}

	for _, r := range []string{workspace.GoModuleFiles, workspace.GoEmbeds, workspace.GoSources} {
		if holding(r) {
			t.Errorf("%s is held by part", r)
		}
	}
}

// Reheld says whether what a reader holds changed: a file found or lost, or
// its part changed, and only of what the reader reads.
func TestReheld(t *testing.T) {
	const upgrade = ".github/workflows/upgrade.yaml"

	line := "- uses: actions/checkout@abc " + mark + "\n"
	before := map[string]map[string]string{marked: {upgrade: line}}
	f := workspace.Files{Inputs: []string{marked, workspace.Attributes}}

	tests := []struct {
		name  string
		after map[string]map[string]string
		want  bool
	}{
		{"the same lines", map[string]map[string]string{
			marked: {upgrade: line},
		}, false},
		{"a line changed", map[string]map[string]string{
			marked: {upgrade: strings.Replace(line, "abc", "def", 1)},
		}, true},
		{"a file found", map[string]map[string]string{
			marked: {upgrade: line, "env.yaml": markedLine},
		}, true},
		{"no file found", map[string]map[string]string{}, true},
	}
	for _, tt := range tests {
		if got := Reheld(f, before, tt.after); got != tt.want {
			t.Errorf("%s: Reheld = %v, want %v", tt.name, got, tt.want)
		}
	}

	other := workspace.Files{Inputs: []string{workspace.Attributes}}
	if Reheld(other, before, map[string]map[string]string{}) {
		t.Error("Reheld reached a reader that reads nothing held by part")
	}
}

// WithFound leaves out what a stand-in held by part finds: Reheld compares
// those files by what is held of them, not by their paths.
func TestWithFoundHeld(t *testing.T) {
	withMarked(t)

	found := map[string][]string{marked: {"env.yaml"}}
	reads := []string{marked, workspace.Attributes}

	f := WithFound(workspace.Files{Inputs: reads}, found, found)
	if want := []string{workspace.Attributes}; len(f.Inputs) != 1 || f.Inputs[0] != want[0] {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}
}
