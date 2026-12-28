// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// FuzzHelp checks that what is read from kong's help is only commands and flags:
// each command's name words alone, and each flag one line, its name without
// dashes or a value.
func FuzzHelp(f *testing.F) {
	for _, help := range []string{
		compactRoot, usualRoot, buildHelp, "", "  ", "  a\n", "  --a=\"\n", "  --a=b...\n       c",
	} {
		f.Add(help)
	}

	f.Fuzz(func(t *testing.T, help string) {
		for _, r := range rows(help) {
			if len(r.Path) == 0 {
				t.Fatalf("rows(%q) gave a command with no name", help)
			}

			for _, word := range r.Path {
				if strings.ContainsAny(word, "<>[]()= \t\n") || word[0] == '-' {
					t.Fatalf("rows(%q) gave the word %q", help, word)
				}
			}
		}

		for _, flag := range parseFlags(help) {
			if flag.Name == "" || flag.Name[0] == '-' || strings.ContainsAny(flag.Name, "=[] \t\n") ||
				strings.ContainsAny(flag.pflag(), "\n") {
				t.Fatalf("parseFlags(%q) gave %+v", help, flag)
			}
		}
	})
}
