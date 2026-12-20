// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// gitRoot is the directory of the git/git function.
const gitRoot = "modules/git/git"

func TestDependencies(t *testing.T) {
	const goMod = `module dagger/apk-tools

go 1.27

require example.com/x v1.0.0

replace (
	github.com/khrisrichardson/khres/modules/git/git => ../../git/git
	github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools => ./
	example.com/x => example.com/y v1.0.0
)
`

	got, err := dependencies("modules/alpinelinux/apk-tools", goMod)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{gitRoot}; !slices.Equal(got, want) {
		t.Errorf("dependencies = %v, want %v", got, want)
	}
}

func TestOrdered(t *testing.T) {
	const a = "modules/a/a"

	byRoot := map[string]*KrmFunction{
		a:       {Name: "a/a"},
		gitRoot: {Name: gitGit},
	}
	deps := map[string][]string{a: {gitRoot, "modules/x/y"}}

	got, err := ordered(byRoot, deps)
	if err != nil {
		t.Fatal(err)
	}

	if got[0].Name != gitGit {
		t.Errorf("first = %s, want %s", got[0].Name, gitGit)
	}

	deps[gitRoot] = []string{a}
	if _, err := ordered(byRoot, deps); err == nil {
		t.Error("a cycle was not reported")
	}
}

// A function's binary is named for its main package's directory, the
// module's own when the main package is its root.
func TestTransformerPaths(t *testing.T) {
	for main, want := range map[string]string{
		"cmd/transform": "/go/src/example.com/tools/git/cmd/transform/transform",
		".":             "/go/src/example.com/tools/git/git",
	} {
		if got := transformerPaths("example.com/tools/git", main).ExecPath; got != want {
			t.Errorf("transformerPaths(%q).ExecPath = %q, want %q", main, got, want)
		}
	}
}
