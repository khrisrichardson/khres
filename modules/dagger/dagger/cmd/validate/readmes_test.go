// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestHasSection(t *testing.T) {
	for contents, want := range map[string]bool{
		"# r\n\n<!-- BEGIN modules -->\n| a |\n<!-- END modules -->\n": true,
		"# r\n\n<!-- BEGIN modules -->\n<!-- END modules -->\n":        true,
		"# r\n\nwritten by hand\n":                                     false,
		"# r\n\n<!-- BEGIN modules -->\n":                              false,
		"# r\n\n<!-- END modules -->\n<!-- BEGIN modules -->\n":        false,
		"# r\n\n<!-- BEGIN modules -->\n<!-- END running -->\n":        false,
	} {
		if got := hasSection(contents); got != want {
			t.Errorf("hasSection(%q) = %v, want %v", contents, got, want)
		}
	}
}

func TestUndocumented(t *testing.T) {
	const (
		tool  = "modules/o/r/cmd/tool"
		other = "apps/web/cmd/serve"
		own   = ".dagger/modules/transform"
	)

	sections := map[string]bool{
		"README.md":             true,
		"modules/o/r/README.md": true,
		"apps/web/README.md":    false,
	}

	tests := []struct {
		name string
		dirs []string
		want []string
	}{
		{"none", nil, nil},
		{"nearest has a section", []string{tool}, nil},
		{"root README covers what has none nearer", []string{own}, nil},
		{
			"nearest has none",
			[]string{other},
			[]string{other + ": apps/web/README.md holds no generated section"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := undocumented(tt.dirs, sections); !slices.Equal(got, tt.want) {
				t.Errorf("undocumented() = %q, want %q", got, tt.want)
			}
		})
	}

	got := undocumented([]string{own}, map[string]bool{})
	if !slices.Equal(got, []string{own + ": no README at or above it"}) {
		t.Errorf("undocumented() with no README = %q", got)
	}
}
