// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// formatBlocks lays out each YAML fence of a Markdown file, counts them, and
// leaves the rest as it is.
func TestFormatBlocks(t *testing.T) {
	in := "Text.\n\n```yaml\nk:\n    - v\n```\n\n```bash\nx:\n    - y\n```\n\n```yml\na: 1\n```\n"
	want := "Text.\n\n```yaml\nk:\n- v\n```\n\n```bash\nx:\n    - y\n```\n\n```yml\na: 1\n```\n"

	got, n, err := formatBlocks(in)
	if err != nil || got != want || n != 2 {
		t.Errorf("formatBlocks = %q, %d, %v; want %q, 2", got, n, err, want)
	}

	if got, n, err := formatBlocks("Text.\n"); err != nil || got != "Text.\n" || n != 0 {
		t.Errorf("formatBlocks of no block = %q, %d, %v", got, n, err)
	}
}

// Every block that does not parse, or that would lose data, is an error by its
// line.
func TestFormatBlocksRefuses(t *testing.T) {
	in := "```yaml\nk: [\n```\n\nText.\n\n```yaml\na: 1\n---\n---\nb: 2\n```\n"

	_, _, err := formatBlocks(in)
	if err == nil {
		t.Fatal("want an error")
	}

	for _, want := range []string{
		"line 1: the YAML block: ", "line 7: the YAML block: ", "3 documents",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("formatBlocks = %v, want it to hold %q", err, want)
		}
	}
}
