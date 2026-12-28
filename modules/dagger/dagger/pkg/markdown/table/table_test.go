// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package table_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
)

// Write pads by how wide a character shows, which for a Han one is two columns.
//
//nolint:gosmopolitan // the Han characters are what is tested
func TestWrite(t *testing.T) {
	want := "| A   | Long header |\n" +
		"| :-- | :---------- |\n" +
		"| 1   | 日本        |\n" +
		"| e\u0301   | \\|          |\n"

	got := table.Write([]string{"A", "Long header"}, [][]string{{"1", "日本"}, {"e\u0301", `\|`}})
	if got != want {
		t.Errorf("Write() =\n%s\nwant\n%s", got, want)
	}

	if got := table.Write([]string{"A"}, nil); got != "| A   |\n| :-- |\n" {
		t.Errorf("Write() of no rows = %q", got)
	}
}

func TestFolded(t *testing.T) {
	want := "<details><summary>2 checks</summary>\n\n| A |\n\n</details>\n"
	if got := table.Folded("| A |\n", "2 checks"); got != want {
		t.Errorf("Folded() = %q, want %q", got, want)
	}
}

// A link leads from the file's directory, to a line when there is one.
func TestLink(t *testing.T) {
	for _, tt := range []struct {
		dir, file string
		line      int
		want      string
	}{
		{".", "a/b/cmd/validate/keys.go", 23, "[x](a/b/cmd/validate/keys.go#L23)"},
		{"a/b", "a/b/cmd/validate", 0, "[x](cmd/validate)"},
		{"docs", "a/b", 0, "[x](../a/b)"},
	} {
		got, err := table.Link(tt.dir, "x", tt.file, tt.line)
		if err != nil || got != tt.want {
			t.Errorf("Link(%q, %q, %d) = %q, %v; want %q", tt.dir, tt.file, tt.line, got, err, tt.want)
		}
	}
}

func TestCell(t *testing.T) {
	for in, want := range map[string]string{
		"the digest, <algorithm>:<hex>.":   `the digest, \<algorithm>:\<hex>.`,
		"a `<code>` span":                  "a `<code>` span",
		"a | b":                            `a \| b`,
		"`^(a|b)$`":                        "`^(a\\|b)$`",
		"e.g. https://crates.io/crates/x.": "e.g. <https://crates.io/crates/x>.",
		`"https://a.dev/os", or`:           `"<https://a.dev/os>", or`,
		"https://a.dev/_x_*":               "<https://a.dev/_x_*>",
		"*.go and a*b":                     `\*.go and a\*b`,
		"`*.go`, _x_, (__y) and a_b":       "`*.go`, \\_x\\_, (\\_\\_y) and a_b",
		"``two``  ticks,\nlines":           "`two` ticks, lines",
	} {
		if got := table.Cell(in); got != want {
			t.Errorf("Cell(%q) = %q, want %q", in, got, want)
		}
	}
}
