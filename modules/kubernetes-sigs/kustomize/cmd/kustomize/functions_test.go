// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"strings"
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

// TestUnexpected checks that images another machine built alike pass in any order, and
// that one built differently, missing or extra on either side fails, named.
func TestUnexpected(t *testing.T) {
	const (
		one     = "ghcr.io/owner/one@sha256:1"
		two     = "ghcr.io/owner/two@sha256:2"
		changed = "ghcr.io/owner/two@sha256:3"
	)

	for name, tt := range map[string]struct {
		built, expected, names []string
	}{
		"alike":              {built: []string{one, two}, expected: []string{one, two}},
		"alike, other order": {built: []string{one, two}, expected: []string{two, one}},
		"built differently": {
			built: []string{one, two}, expected: []string{one, changed}, names: []string{two, changed},
		},
		"not expected":        {built: []string{one, two}, expected: []string{one}, names: []string{two}},
		"expected, not built": {built: []string{one}, expected: []string{one, two}, names: []string{two}},
	} {
		t.Run(name, func(t *testing.T) {
			err := unexpected(tt.built, tt.expected)
			if errors.Is(err, errUnexpected) != (len(tt.names) > 0) {
				t.Fatalf("unexpected = %v, want it to name %q", err, tt.names)
			}

			for _, ref := range tt.names {
				if !strings.Contains(err.Error(), ref) {
					t.Errorf("unexpected = %v, want it to name %s", err, ref)
				}
			}

			if err != nil && strings.Contains(err.Error(), one) {
				t.Errorf("unexpected = %v, want no mention of %s", err, one)
			}
		})
	}
}
