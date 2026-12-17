// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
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

// A change within a record's Decision section, its subsections included,
// changes the section; a change to the title or to another section does not.
func TestDecisionSection(t *testing.T) {
	const record = "# 1. A title\n\n## Context\n\nWhy.\n\n## Decision\n\nWhat.\n\n" +
		"### Detail\n\nMore.\n\n## Alternatives\n\nOthers.\n"

	for _, tc := range []struct {
		name, before, after string
		changed             bool
	}{
		{"the same record", record, record, false},
		{
			"another section's wording",
			record, strings.Replace(record, "Why.", "Why, said again.", 1), false,
		},
		{"the title", record, strings.Replace(record, "A title", "Another title", 1), false},
		{
			"the decision's wording",
			record, strings.Replace(record, "What.", "What else.", 1), true,
		},
		{
			"a subsection of the decision",
			record, strings.Replace(record, "More.", "Less.", 1), true,
		},
	} {
		if got := decisionSection(tc.before) != decisionSection(tc.after); got != tc.changed {
			t.Errorf("%s: changed = %v, want %v", tc.name, got, tc.changed)
		}
	}
}
