// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"maps"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

func TestSourceFile(t *testing.T) {
	const commit = "e3d06c54f00dd1d4a29d4d3a4d0b1d8b5e1c2a3b"
	for contents, want := range map[string]string{
		"{tag}":       "v1.14.8",
		"{commit:8}":  "e3d06c54",
		"{commit}":    commit,
		"{commit:99}": commit,
		"siderolabs":  "siderolabs",
	} {
		if got := cli.SourceFile(contents, "v1.14.8", commit); got != want {
			t.Errorf("SourceFile(%q) = %q, want %q", contents, got, want)
		}
	}
}

// Raised raises a Go module that both name to the later of its two versions,
// by the order of versions and not of their text, and changes neither.
func TestRaised(t *testing.T) {
	s := cli.SourceInstall{
		Requires: map[string]string{"a": "v1.9.0", "b": "v2.0.0", "c": "v0.3.0"},
		Floors:   map[string]string{"a": "v1.10.0", "b": "v1.0.0", "d": "v0.1.0"},
	}

	want := map[string]string{"a": "v1.10.0", "b": "v2.0.0", "c": "v0.3.0", "d": "v0.1.0"}
	if got := s.Raised(); !maps.Equal(got, want) {
		t.Errorf("Raised = %v, want %v", got, want)
	}

	if s.Requires["a"] != "v1.9.0" || len(s.Requires) != 3 {
		t.Errorf("Raised changed what the build requires to %v", s.Requires)
	}
}
