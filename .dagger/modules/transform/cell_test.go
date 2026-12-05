// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestCell(t *testing.T) {
	for in, want := range map[string]string{
		"the digest, <algorithm>:<hex>.":   `the digest, \<algorithm>:\<hex>.`,
		"a `<code>` span":                  "a `<code>` span",
		"a | b":                            `a \| b`,
		"`^(a|b)$`":                        "`^(a\\|b)$`",
		"e.g. https://crates.io/crates/x.": "e.g. <https://crates.io/crates/x>.",
		`"https://a.dev/os", or`:           `"<https://a.dev/os>", or`,
	} {
		if got := cell(in); got != want {
			t.Errorf("cell(%q) = %q, want %q", in, got, want)
		}
	}
}
