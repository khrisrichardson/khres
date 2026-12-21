// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// FuzzCompletions checks that what a CLI's __complete prints yields only
// subcommands: never a directive, a flag, help or completion, and never a
// verb or help that runs onto another line.
func FuzzCompletions(f *testing.F) {
	for _, stdout := range []string{
		"analyze\tAnalyze a token\ncompletion\tGenerate completions\nhelp\tHelp\n:4\n",
		"build\nversion\tPrint the version\n--flag\tA required flag\n:36\n" +
			"Completion ended with directive\n",
	} {
		f.Add(stdout)
	}

	f.Fuzz(func(t *testing.T, stdout string) {
		for verb, short := range completions(stdout) {
			switch {
			case verb == "" || strings.ContainsAny(verb, "\t\n"):
				t.Errorf("completions(%q) yielded the verb %q", stdout, verb)
			case strings.HasPrefix(verb, ":") || strings.HasPrefix(verb, "-"):
				t.Errorf("completions(%q) yielded the directive or flag %q", stdout, verb)
			case verb == cobraHelp || verb == "completion":
				t.Errorf("completions(%q) yielded %q", stdout, verb)
			case strings.Contains(short, "\n"):
				t.Errorf("completions(%q) yielded help %q across lines", stdout, short)
			}
		}
	})
}
