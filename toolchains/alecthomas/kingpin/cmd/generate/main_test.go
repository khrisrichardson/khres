// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// Realistic kingpin --help-long output: a nested command with flags and
// positional arguments, a top-level command, and the built-in help command.
const helpLong = `usage: trufflehog [<flags>] <command> [<args> ...]

TruffleHog is a tool for finding credentials.

Flags:
  -h, --help  Show context-sensitive help.

Commands:
help [<command>...]
    Show help.

git [<flags>] <uri>
    Find credentials in git repositories.

    --branch=BRANCH  Branch to scan.

analyze github [<flags>]
    Analyze a GitHub token.

`

func TestParse(t *testing.T) {
	got := parse(helpLong)

	want := []string{
		"git\tFind credentials in git repositories.",
		"analyze github\tAnalyze a GitHub token.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("parse = %q, want %q", got, want)
	}
}

func TestParseWithoutCommands(t *testing.T) {
	if got := parse("usage: tool [<flags>]\n\nFlags:\n  -h, --help  Show help.\n"); got != nil {
		t.Errorf("parse = %q, want nil", got)
	}
}
