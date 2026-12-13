// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"
)

func TestHelpSection(t *testing.T) {
	const out = `Go is a tool for managing Go source code.

Usage:

	go <command> [arguments]

The commands are:

	bug         start a bug report
	build       compile packages and dependencies
	help        is not a command a binding runs
	mod         module maintenance

Use "go help <command>" for more information about a command.

Additional help topics:

	buildmode   build modes
`

	got := slices.Collect(maps.Keys(maps.Collect(helpSection(out))))
	slices.Sort(got)

	if want := []string{"bug", verbBuild, "mod"}; !slices.Equal(got, want) {
		t.Errorf("verbs = %q; want %q", got, want)
	}

	shorts := maps.Collect(helpSection(out))
	if got, want := shorts[verbBuild], "compile packages and dependencies"; got != want {
		t.Errorf("build = %q; want %q", got, want)
	}

	var order []string
	for verb := range helpSection(out) {
		order = append(order, verb)
		if verb == verbBuild {
			break
		}
	}

	if want := []string{"bug", verbBuild}; !slices.Equal(order, want) {
		t.Errorf("stopped early, got %q; want %q", order, want)
	}

	if got := maps.Collect(helpSection("usage: go mod <command>\n")); len(got) != 0 {
		t.Errorf("output with no command section yields %v", got)
	}
}
