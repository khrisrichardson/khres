// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discover

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// The pins are held by their lines, and no other stand-in holds part of a file.
func TestHolding(t *testing.T) {
	if !holding(workspace.PinnedFiles) {
		t.Errorf("%s is not held by part", workspace.PinnedFiles)
	}

	for _, r := range []string{workspace.ClusterTemplates, workspace.GoEmbeds, workspace.GoSources} {
		if holding(r) {
			t.Errorf("%s is held by part", r)
		}
	}
}

// Reheld says whether what a reader holds changed: a file found or lost, or
// its part changed, and only of what the reader reads.
func TestReheld(t *testing.T) {
	const upgrade = ".github/workflows/upgrade.yaml"

	pin := "- uses: actions/checkout@abc # kpt-set: ${actions/checkout}\n"
	before := map[string]map[string]string{workspace.PinnedFiles: {upgrade: pin}}
	f := workspace.Files{Inputs: []string{workspace.PinnedFiles, workspace.Attributes}}

	tests := []struct {
		name  string
		after map[string]map[string]string
		want  bool
	}{
		{"the same pins", map[string]map[string]string{
			workspace.PinnedFiles: {upgrade: pin},
		}, false},
		{"a pin moved", map[string]map[string]string{
			workspace.PinnedFiles: {upgrade: strings.Replace(pin, "abc", "def", 1)},
		}, true},
		{"a file found", map[string]map[string]string{
			workspace.PinnedFiles: {upgrade: pin, "env.yaml": "A: b # kpt-set: ${c}\n"},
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
		t.Error("Reheld reached a reader that reads no pins")
	}
}

// WithFound leaves out what a stand-in held by part finds: Reheld compares
// those files by what is held of them, not by their paths.
func TestWithFoundHeld(t *testing.T) {
	found := map[string][]string{workspace.PinnedFiles: {"env.yaml"}}
	reads := []string{workspace.PinnedFiles, workspace.Attributes}

	f := WithFound(workspace.Files{Inputs: reads}, found, found)
	if want := []string{workspace.Attributes}; len(f.Inputs) != 1 || f.Inputs[0] != want[0] {
		t.Errorf("Inputs = %q, want %q", f.Inputs, want)
	}
}
