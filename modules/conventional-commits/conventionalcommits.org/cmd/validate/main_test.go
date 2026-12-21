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

// adrTools and madr are records of the two templates, as their own templates
// lay them out; numbered is notes that are no record, named as a record is.
const (
	adrTools = "# 1. A title\n\nDate: 2021-01-01\n\n## Status\n\nAccepted\n\n" +
		"## Context\n\nWhy.\n\n## Decision\n\nWhat.\n\n### Detail\n\nMore.\n\n" +
		"## Consequences\n\nThen.\n"
	madr = "---\nstatus: accepted\n---\n\n# A title\n\n" +
		"## Context and Problem Statement\n\nWhy.\n\n## Considered Options\n\n* One\n* Two\n\n" +
		"## Decision Outcome\n\nChosen option: One.\n\n### Consequences\n\n* Good.\n\n" +
		"## Pros and Cons of the Options\n\nSome.\n"
	numbered = "# Notes\n\n## Decision\n\nWhat.\n\n## Later\n\nMore.\n"
)

// A record is known by its template's sections, whatever its file's name, and
// a change within its decision section, subsections included, changes the
// decision; a change elsewhere, or to a file that is no record, does not.
func TestDecisionChanged(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		changed             bool
	}{
		{"the same record", adrTools, adrTools, false},
		{"an adr-tools decision", adrTools, strings.Replace(adrTools, "What.", "What else.", 1), true},
		{"an adr-tools subsection", adrTools, strings.Replace(adrTools, "More.", "Less.", 1), true},
		{"a MADR decision", madr, strings.Replace(madr, "One.", "Two.", 1), true},
		{
			"a MADR outcome's consequences",
			madr, strings.Replace(madr, "* Good.", "* Bad.", 1), true,
		},
		{"an adr-tools context", adrTools, strings.Replace(adrTools, "Why.", "Why so.", 1), false},
		{"a MADR option", madr, strings.Replace(madr, "* Two", "* Three", 1), false},
		{"a title", adrTools, strings.Replace(adrTools, "A title", "Another", 1), false},
		{"notes no template holds", numbered, strings.Replace(numbered, "What.", "Else.", 1), false},
		{
			"a decision in a code block",
			numbered + "\n```\n## Context\n```\n", numbered + "\n```\n## Context\n```\nElse.\n",
			false,
		},
		{
			"a record that stops being one",
			adrTools, strings.Replace(adrTools, "## Decision\n", "## Choice\n", 1), true,
		},
	} {
		if got := decisionChanged(tc.before, tc.after); got != tc.changed {
			t.Errorf("%s: changed = %v, want %v", tc.name, got, tc.changed)
		}
	}
}

// changedDecisions reads every modified Markdown file, as markdownFiles
// includes them, and its name decides nothing: a record named by a date or an
// ADR number needs a reason for a changed decision, a numbered file of notes
// never does, and a record's wording outside its decision needs none.
func TestDecisionRecordNames(t *testing.T) {
	files := map[string][2]string{
		"docs/adr/20210101-title.md": {adrTools, strings.Replace(adrTools, "What.", "Else.", 1)},
		"ADR-001.md":                 {madr, strings.Replace(madr, "One.", "Two.", 1)},
		"notes/0001-notes.md":        {numbered, strings.Replace(numbered, "What.", "Else.", 1)},
		"0002-wording.md":            {adrTools, strings.Replace(adrTools, "Why.", "Why so.", 1)},
	}

	var changed []string

	for name, f := range files {
		if decisionChanged(f[0], f[1]) {
			changed = append(changed, name)
		}
	}

	slices.Sort(changed)

	if want := []string{"ADR-001.md", "docs/adr/20210101-title.md"}; !slices.Equal(changed, want) {
		t.Errorf("changed = %v, want %v", changed, want)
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

// A commit that changes a record's decision section passes only when git reads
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

	// changed returns the records HEAD changes the decision section of, when it
	// changes record from before to after.
	changed := func(after string) []string {
		if !decisionChanged(before, after) {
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
			"a change outside the decision section with no trailers",
			header + signed, changed(strings.Replace(before, "Why.", "Why, again.", 1)), true,
		},
	} {
		found := checkMessage(tc.message, gitTrailers(t, tc.message), tc.changed)
		if (len(found) == 0) != tc.ok {
			t.Errorf("%s: checkMessage = %v, want ok %v", tc.name, found, tc.ok)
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
