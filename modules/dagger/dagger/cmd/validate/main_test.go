// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestEmptyDirectories(t *testing.T) {
	const (
		dir    = "a/"
		sub    = dir + "b/"
		file   = dir + "c.go"
		other  = "ab/"
		single = "c/"
	)

	tests := []struct {
		name  string
		paths []string
		want  []string
	}{
		{"none", nil, nil},
		{"files only", []string{"x.go", "y.go"}, nil},
		{"full directory", []string{dir, file}, nil},
		{"empty directory", []string{dir, "x.go"}, []string{dir}},
		{"empty inside full", []string{dir, sub, file}, []string{sub}},
		{"nested empty", []string{dir, sub, sub + "d/"}, []string{sub + "d/"}},
		{"sibling prefix", []string{dir, other, other + "x.go"}, []string{dir}},
		{"unsorted", []string{file, single, dir}, []string{single}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := emptyDirectories(tt.paths); !slices.Equal(got, tt.want) {
				t.Errorf("emptyDirectories(%q) = %q, want %q", tt.paths, got, tt.want)
			}
		})
	}
}
