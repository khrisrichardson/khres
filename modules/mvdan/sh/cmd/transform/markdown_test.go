// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestBlockScript(t *testing.T) {
	if got, want := blockScript("a/README.md", 2), ".shell-blocks/a/README.md/2.sh"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// An error in a staged block is reported at its line of the Markdown file, and
// one that names no staged block is not reported as a block's.
func TestBlockErrors(t *testing.T) {
	places := map[string]place{
		".shell-blocks/a.md/0.sh": {"a.md", 3}, ".shell-blocks/b.md/1.sh": {"b.md", 10},
	}
	stderr := ".shell-blocks/a.md/0.sh:1:1: `if <cond>` must be followed by `then`\n" +
		".shell-blocks/b.md/1.sh:2:5: reached EOF\n.shell-blocks/c.md/0.sh:1:1: other\nno error\n"
	want := "a.md:4:1: `if <cond>` must be followed by `then`\nb.md:12:5: reached EOF"

	if err := blockErrors(stderr, places); err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}

	if err := blockErrors("no error\n", places); err != nil {
		t.Errorf("got %v from output with no error", err)
	}
}
