// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// fence opens and closes a fenced code block.
const fence = "```"

// printWidth reads the width Prettier gives, which may be none at all, and
// refuses what is no width.
func TestPrintWidth(t *testing.T) {
	t.Parallel()

	for printed, want := range map[string]int{"80": 80, "100": 100, "Infinity": math.MaxInt} {
		if got, err := printWidth(printed); err != nil || got != want {
			t.Errorf("printWidth(%q) = %d, %v; want %d", printed, got, err, want)
		}
	}

	for _, printed := range []string{"", "0", "-1", "wide", "80.5", "null"} {
		if got, err := printWidth(printed); err == nil {
			t.Errorf("printWidth(%q) = %d; want an error", printed, got)
		}
	}
}

// wideShellLines finds a wide line in each shell language's block, indented or
// fenced with tildes, and leaves alone wide lines outside shell blocks, those
// with no space past the width, and those within it.
func TestWideShellLines(t *testing.T) {
	long := "dagger call example --source=clusters --template=khres.yaml --name=a"
	url := "curl -L https://example.com/" + strings.Repeat("a", 40)
	md := strings.Join([]string{
		"# Title",          // 1
		"",                 // 2
		long,               // 3: prose
		"```bash",          // 4
		"echo short",       // 5
		long,               // 6: wide
		url,                // 7: no space past the width
		fence,              // 8
		"```yaml",          // 9
		long,               // 10: not shell
		fence,              // 11
		"- a list item",    // 12
		"",                 // 13
		"  ~~~~sh",         // 14
		"  " + long,        // 15: wide
		"  ~~~",            // 16: too short to close
		"  ~~~~",           // 17
		"```shell title=x", // 18
		long,               // 19: wide
		"````",             // 20
		fence,              // 21
	}, "\n")
	got := wideShellLines(md, 40)

	lines := make([]int, 0, len(got))
	for _, w := range got {
		lines = append(lines, w.line)
	}

	if want := []int{6, 15, 19}; !slices.Equal(lines, want) {
		t.Errorf("wideShellLines found lines %v, want %v", lines, want)
	}

	if got[0].width != len(long) {
		t.Errorf("line 6 is %d wide, want %d", got[0].width, len(long))
	}
}

// columns counts a tab to the next tab stop, as GitHub draws it, and gives
// the text past the width.
func TestColumns(t *testing.T) {
	for _, tt := range []struct {
		line string
		n    int
		past string
	}{
		{"abcdef", 6, "ef"},
		{"\tab", 10, "ab"},
		{"ab\tc", 9, "c"},
		{"abc", 3, ""},
	} {
		if n, past := columns(tt.line, 4); n != tt.n || past != tt.past {
			t.Errorf("columns(%q, 4) = %d, %q; want %d, %q", tt.line, n, past, tt.n, tt.past)
		}
	}
}

// A block without a language, or one whose language merely starts like a
// shell's, is not a shell block.
func TestWideShellLinesLanguage(t *testing.T) {
	long := "a b " + strings.Repeat("c ", 30)
	for _, open := range []string{fence, "```bashrc", "```console"} {
		if got := wideShellLines(open+"\n"+long+"\n```\n", 20); len(got) != 0 {
			t.Errorf("wideShellLines found %v in a %s block", got, open)
		}
	}
}

// TestWideResult checks that a wide line's result names its file and line,
// its width and the width it is past.
func TestWideResult(t *testing.T) {
	t.Parallel()

	r := wideResult("README.md", wideLine{line: 12, width: 95}, 80)

	if got := *r.Message.Text; got != "a shell line 95 characters wide, past 80: "+
		"break it with a backslash" {
		t.Errorf("message = %q", got)
	}

	l := r.Locations[0].PhysicalLocation
	if *l.ArtifactLocation.URI != "README.md" || *l.Region.StartLine != 12 {
		t.Errorf("location = %s:%d, want README.md:12", *l.ArtifactLocation.URI,
			*l.Region.StartLine)
	}
}
