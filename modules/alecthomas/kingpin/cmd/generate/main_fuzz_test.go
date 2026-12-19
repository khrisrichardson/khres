// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// FuzzParse checks that what parse reads from kingpin's --help-long output is
// only commands: each entry one line of words and a tab before its description,
// no word a flag or an argument placeholder, and never the help command.
func FuzzParse(f *testing.F) {
	f.Add(helpLong)
	f.Add("usage: tool [<flags>]\n\nFlags:\n  -h, --help  Show help.\n")
	f.Add("usage: tool\n\nCommands:\nrun\n")
	f.Add("\nCommands:\n\tindented [<flags>]\n    A command.\n")

	f.Fuzz(func(t *testing.T, help string) {
		for _, entry := range parse(help) {
			verbs, description, ok := strings.Cut(entry, "\t")

			words := strings.Fields(verbs)
			if !ok || len(words) == 0 || words[0] == "help" || strings.Join(words, " ") != verbs ||
				strings.Contains(description, "\n") {
				t.Fatalf("parse(%q) yielded %q", help, entry)
			}

			for _, w := range words {
				if strings.ContainsAny(w[:1], "[<-") {
					t.Fatalf("parse(%q) yielded %q, with the placeholder %q", help, entry, w)
				}
			}
		}
	})
}
