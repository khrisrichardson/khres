// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// A project README gets its running table under its own Running it heading,
// whatever the heading's level and even when it ends there, or in a section of
// its own at its end.
func TestWithRunningSection(t *testing.T) {
	markers := runningBegin + "\n" + runningEnd + "\n"
	for in, want := range map[string]string{
		"# p\n\n### Running it\n\nProse.\n": "# p\n\n### Running it\n\n" + markers + "\nProse.\n",
		"# p\n":                             "# p\n\n## Running it\n\n" + markers,
		"# p\n\n## Running it\n":            "# p\n\n## Running it\n\n" + markers,
	} {
		if got := withRunningSection(in); got != want {
			t.Errorf("withRunningSection(%q) = %q, want %q", in, got, want)
		}
	}
}

// A collapsed table is folded in a <details> element under its summary, and
// its rows are those under its header.
func TestCollapse(t *testing.T) {
	table := "| A | B |\n| :--- | :--- |\n| 1 | 2 |\n| 3 | 4 |\n"
	if got := rows(table); got != 2 {
		t.Errorf("rows() = %d, want 2", got)
	}
	want := "<details><summary>2 checks</summary>\n\n" + table + "\n</details>\n"
	if got := collapse(table, "2 checks"); got != want {
		t.Errorf("collapse() = %q, want %q", got, want)
	}
}
