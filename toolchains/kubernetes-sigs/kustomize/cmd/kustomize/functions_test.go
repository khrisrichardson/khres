// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// gitRoot is the directory of the git/git function.
const gitRoot = "toolchains/git/git"

func TestDependencies(t *testing.T) {
	const goMod = `module dagger/apk-tools

go 1.27

require example.com/x v1.0.0

replace (
	github.com/khrisrichardson/khres/toolchains/git/git => ../../git/git
	github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools => ./
	example.com/x => example.com/y v1.0.0
)
`

	got, err := dependencies("toolchains/alpinelinux/apk-tools", goMod)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{gitRoot}; !slices.Equal(got, want) {
		t.Errorf("dependencies = %v, want %v", got, want)
	}
}

func TestOrdered(t *testing.T) {
	const a = "toolchains/a/a"

	byRoot := map[string]*KrmFunction{
		a:       {Name: "a/a"},
		gitRoot: {Name: gitGit},
	}
	deps := map[string][]string{a: {gitRoot, "toolchains/x/y"}}

	got, err := ordered(byRoot, deps)
	if err != nil {
		t.Fatal(err)
	}

	if got[0].Name != gitGit {
		t.Errorf("first = %s, want git/git", got[0].Name)
	}

	deps[gitRoot] = []string{a}
	if _, err := ordered(byRoot, deps); err == nil {
		t.Error("a cycle was not reported")
	}
}
