// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"slices"
	"testing"
)

func TestDependencies(t *testing.T) {
	goMod, err := os.ReadFile("../../../../alpinelinux/apk-tools/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	got, err := dependencies("toolchains/alpinelinux/apk-tools", string(goMod))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "toolchains/git/git") {
		t.Errorf("dependencies = %v, want toolchains/git/git among them", got)
	}
}

func TestOrdered(t *testing.T) {
	const a = "toolchains/a/a"
	byRoot := map[string]*KrmFunction{
		a:                    {Name: "a/a"},
		"toolchains/git/git": {Name: gitGit},
	}
	deps := map[string][]string{a: {"toolchains/git/git", "toolchains/x/y"}}
	got, err := ordered(byRoot, deps)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Name != gitGit {
		t.Errorf("first = %s, want git/git", got[0].Name)
	}
	deps["toolchains/git/git"] = []string{a}
	if _, err := ordered(byRoot, deps); err == nil {
		t.Error("a cycle was not reported")
	}
}
