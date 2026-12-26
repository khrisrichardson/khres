// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// TestScripts checks that each shell block of a Markdown file is a script in
// the shell its fence names, whose lines have the numbers they have in the
// file, and that no other block is one.
func TestScripts(t *testing.T) {
	const document = "```sh\necho posix\n```\n" +
		"\nProse, and `code`.\n\n" +
		"```bash title=\"x\"\necho bash\n\necho again\n```\n" +
		"```go\nvar _ = \"echo go\"\n```\n" +
		"```shellsession\n$ echo session\n```\n" +
		"```shell\necho shell\n```\n"

	want := []struct{ shell, first, last string }{
		{"sh", "echo posix", "echo posix"},
		{"bash", "echo bash", "echo again"},
		{"bash", "echo shell", "echo shell"},
	}

	got := scripts(document)
	if len(got) != len(want) {
		t.Fatalf("%d scripts, want %d: %q", len(got), len(want), got)
	}

	lines := strings.Split(document, "\n")

	for i, w := range want {
		script := strings.Split(strings.TrimSuffix(got[i], "\n"), "\n")
		if script[0] != "# shellcheck shell="+w.shell {
			t.Errorf("script %d starts with %q, want the shell %s", i, script[0], w.shell)
		}

		if script[len(script)-1] != w.last {
			t.Errorf("script %d ends with %q, want %q", i, script[len(script)-1], w.last)
		}

		for n, line := range script[1:] {
			if line != "" && line != lines[n+1] {
				t.Errorf("script %d: line %d is %q, and the file's is %q", i, n+2, line, lines[n+1])
			}
		}

		if !strings.Contains(got[i], "\n"+w.first+"\n") {
			t.Errorf("script %d does not hold %q: %q", i, w.first, got[i])
		}
	}
}

// TestScriptsNone checks that a file with no shell block has no script.
func TestScriptsNone(t *testing.T) {
	if got := scripts("# Title\n\n```go\nfunc f() {}\n```\n"); len(got) > 0 {
		t.Errorf("scripts = %q, want none", got)
	}
}
