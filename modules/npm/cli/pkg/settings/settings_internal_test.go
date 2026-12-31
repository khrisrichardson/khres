// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package settings

import "testing"

// plain reads a key or a value as npm's own reader of INI files does.
func TestPlain(t *testing.T) {
	for text, want := range map[string]string{
		"":               "",
		"  a b\t":        "a b",
		`"a;b"`:          "a;b",
		`'a#b'`:          "a#b",
		`"\u0040a"`:      "@a",
		`'\u0040a'`:      `\u0040a`,
		`"a\qb"`:         `a\qb`,
		`"`:              `"`,
		"'":              "'",
		`""`:             "",
		`"a"b`:           `"a"b`,
		"a ; b":          "a",
		"a # b":          "a",
		`a\;b\#c\\d\e f`: `a;b#c\d\e f`,
	} {
		if got := plain(text); got != want {
			t.Errorf("plain(%q) = %q, want %q", text, got, want)
		}
	}
}
