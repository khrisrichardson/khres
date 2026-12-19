// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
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

// gitTrailers returns the trailers git interpret-trailers --parse reads from
// message, with no configuration of this machine's to change how it reads
// them. It skips the test without a git binary, the one the check runs.
func gitTrailers(t *testing.T, message string) []release.Trailer {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found; the check reads trailers with git interpret-trailers")
	}

	command := exec.CommandContext(t.Context(), "git", "interpret-trailers", "--parse")
	command.Stdin = strings.NewReader(message)

	command.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "HOME="+t.TempDir())

	out, err := command.Output()
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}

	trailers, err := release.ParseTrailers(string(out))
	if err != nil {
		t.Fatal(err)
	}

	return trailers
}

// A commit that changes a record's Decision section passes only when git reads
// a Decision-Reason and a Link from its message, which it does from the last
// paragraph alone; a commit that adds a record, or changes another section of
// one, needs neither.
func TestDecisionTrailers(t *testing.T) {
	const (
		header = "docs: change a decision\n\nThe body.\n\n"
		reason = "Decision-Reason: the check moved to the release package\n"
		link   = "Link: issue:#276\n"
		signed = "Signed-off-by: A Person <a.person@example.com>\n"
		record = "docs/decisions/0001-a-title.md"
		before = "# 1. A title\n\n## Context\n\nWhy.\n\n## Decision\n\nWhat.\n"
	)

	// changed returns the records HEAD changes the Decision section of, when it
	// changes record from before to after.
	changed := func(after string) []string {
		if decisionSection(before) == decisionSection(after) {
			return nil
		}

		return []string{record}
	}

	for _, tc := range []struct {
		name, message string
		changed       []string
		ok            bool
	}{
		{
			"trailers in the last paragraph",
			header + reason + link + signed,
			changed(strings.Replace(before, "What.", "What else.", 1)), true,
		},
		{
			"trailers in a paragraph before the last",
			header + reason + link + "\n" + signed,
			changed(strings.Replace(before, "What.", "What else.", 1)), false,
		},
		{
			// Git reads a last paragraph that is mostly prose only when it
			// also holds a trailer git writes, such as Signed-off-by.
			"trailers after wrapped prose in the last paragraph",
			header + "BREAKING CHANGE: it is gone, and\nwhat replaces it is named\n" +
				"over three lines.\n" + reason + link,
			changed(strings.Replace(before, "What.", "What else.", 1)), false,
		},
		{
			"no trailers",
			header + signed,
			changed(strings.Replace(before, "What.", "What else.", 1)), false,
		},
		{
			// A record HEAD adds is not a modified path, so none is changed.
			"a new record with no trailers",
			header + signed, nil, true,
		},
		{
			"a change outside the Decision section with no trailers",
			header + signed, changed(strings.Replace(before, "Why.", "Why, again.", 1)), true,
		},
	} {
		err := checkMessage(tc.message, gitTrailers(t, tc.message), tc.changed)
		if (err == nil) != tc.ok {
			t.Errorf("%s: checkMessage = %v, want ok %v", tc.name, err, tc.ok)
		}
	}
}

// A merge that brings one commit passes, as does a commit that merges nothing;
// one that brings two, the most mergedCommits counts, fails.
func TestOneCommit(t *testing.T) {
	for merged, fails := range map[int]bool{0: false, 1: false, 2: true} {
		if err := oneCommit(merged); (err != nil) != fails {
			t.Errorf("%d commits merged: error %v, want failure %v", merged, err, fails)
		}
	}
}
