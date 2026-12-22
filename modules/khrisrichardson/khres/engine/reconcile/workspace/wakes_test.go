// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import "testing"

const (
	docs    = "transform/docs"
	readme  = "README.md"
	gitLog  = "git-validate/log"
	goTest  = "go-validate/test"
	aGoFile = "pkg/a.go"
)

// The tally counts each generator and check once a commit, the most woken
// first, and each path once a commit however often it is listed; a check that
// reads the Git history names no path. With durations, the check jobs follow,
// each module counted once a commit, the most minutes first.
func TestTally(t *testing.T) {
	wakes := []Woke{
		{
			Commit:     "a",
			Generators: map[string][]string{docs: {readme, readme}},
			Checks: map[string][]string{
				goTest:            {aGoFile},
				"go-validate/vet": {aGoFile},
				gitLog:            nil,
			},
		},
		{
			Commit:     "b",
			Generators: map[string][]string{docs: {"docs/x.md", readme}},
			Checks:     map[string][]string{gitLog: nil, goTest: {"pkg/b.go"}},
		},
		{Commit: "c", Checks: map[string][]string{gitLog: nil}},
	}

	want := "**Wakes:** 3 commits.\n" +
		"\n| Generator | Woken | Most often by |\n| :-- | --: | :-- |\n" +
		"| `transform/docs` | 2 of 3 | `README.md` (2), `docs/x.md` (1) |\n" +
		"\n| Check | Woken | Most often by |\n| :-- | --: | :-- |\n" +
		"| `git-validate/log` | 3 of 3 | — |\n" +
		"| `go-validate/test` | 2 of 3 | `pkg/a.go` (1), `pkg/b.go` (1) |\n" +
		"| `go-validate/vet` | 1 of 3 | `pkg/a.go` (1) |\n"
	if got := Tally(wakes, nil); got != want {
		t.Errorf("Tally =\n%s\nwant\n%s", got, want)
	}

	want += "\n| Check job | Woken | Job (s) | CI (min) |\n| :-- | --: | --: | --: |\n" +
		"| `go-validate` | 2 | 300 | 10 |\n" +
		"| `git-validate` | 3 | 60 | 3 |\n"
	if got := Tally(wakes, map[string]int{"go-validate": 300, "git-validate": 60}); got != want {
		t.Errorf("Tally =\n%s\nwant\n%s", got, want)
	}
}

// A row names the paths that woke it most often, and how many more.
func TestTop(t *testing.T) {
	got := top(map[string]int{"a": 1, "b": 4, "c": 2, "d": 2})
	if want := "`b` (4), `c` (2), `d` (2) and 1 more"; got != want {
		t.Errorf("top = %q, want %q", got, want)
	}
}
