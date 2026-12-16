// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
)

// A .conform.yaml that lists the release package's types agrees with it; one
// with a type more, or a type less, does not.
func TestConformTypes(t *testing.T) {
	want := withoutDefaults(release.Types)

	for _, tc := range []struct {
		types string
		agree bool
	}{
		{"[test, style, release, refactor, perf, docs, chore]", true},
		{"[chore, docs, perf, refactor, release, style, test, wip]", false},
		{"[chore, docs, perf, refactor, release, style]", false},
	} {
		got, err := conformTypes("policies:\n- type: commit\n  spec:\n    conventional:\n" +
			"      types: " + tc.types + "\n")
		if err != nil {
			t.Fatal(err)
		}

		if slices.Equal(got, want) != tc.agree {
			t.Errorf("types %s: agree = %v, want %v", tc.types, !tc.agree, tc.agree)
		}
	}
}
