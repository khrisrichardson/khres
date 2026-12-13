// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// formatYAML writes two spaces deep, with sequences at their parent key's
// indentation, and keeps comments, key order and literal blocks.
func TestFormatYAML(t *testing.T) {
	in := "---\n# Head.\nz:\n    items:\n        - a # kpt-set: ${a}\n        - b\n" +
		"a: |\n    one\n    two\n"
	want := "# Head.\nz:\n  items:\n  - a # kpt-set: ${a}\n  - b\na: |\n  one\n  two\n"

	got, err := formatYAML(in)
	if err != nil || got != want {
		t.Errorf("formatYAML = %q, %v; want %q", got, err, want)
	}
}

// formatYAMLBlocks formats each YAML fence of a Markdown file and leaves the
// rest, and a block that does not parse is an error.
func TestFormatYAMLBlocks(t *testing.T) {
	in := "Text.\n\n```yaml\nk:\n    - v\n```\n\n```bash\nx:\n    - y\n```\n"
	want := "Text.\n\n```yaml\nk:\n- v\n```\n\n```bash\nx:\n    - y\n```\n"

	got, err := formatYAMLBlocks(in)
	if err != nil || got != want {
		t.Errorf("formatYAMLBlocks = %q, %v; want %q", got, err, want)
	}

	bad := "```yaml\nk: [\n```\n\nText.\n\n```yaml\nj: [\n```\n"

	_, err = formatYAMLBlocks(bad)
	if err == nil || !strings.Contains(err.Error(), "line 1:") ||
		!strings.Contains(err.Error(), "line 7:") {
		t.Errorf("formatYAMLBlocks = %v, want both bad blocks by line", err)
	}
}
