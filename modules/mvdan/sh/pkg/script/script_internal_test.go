// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package script

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The scripts the tests find: one by its extension, one by its shebang.
const (
	byExtension = "bin/build.sh"
	byShebang   = "bin/run"
)

// scripts is the workspace the tests find in: a script by its extension, one
// by its shebang, a generated one, a file that holds a script, and one that has none.
var scripts = tree.Files{
	byExtension:            "echo build\n",
	byShebang:              "#!/usr/bin/env bash\necho run\n",
	"gen/stub.sh":          "echo generated\n",
	"Dockerfile":           "FROM x\nRUN <<E\n#!/bin/sh\necho run\nE\n",
	"README.md":            "Run bin/run.\n",
	declaration.Attributes: "gen/** linguist-generated=true\n",
}

// Each hand-written script is an item, keyed by its path, that reads itself.
func TestItems(t *testing.T) {
	got, err := items(t.Context(), scripts)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{byExtension: {byExtension}, byShebang: {byShebang}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

// The patterns are every shell extension, and each file with a shell's
// shebang, generated or not.
func TestPatterns(t *testing.T) {
	got, err := patterns(t.Context(), scripts)
	if err != nil {
		t.Fatal(err)
	}

	want := slices.Sorted(slices.Values(append(slices.Clone(extensions), byShebang)))
	if !slices.Equal(got, want) {
		t.Errorf("patterns = %q, want %q", got, want)
	}
}

// A first line is a shell's shebang wherever shfmt reads it as one.
func TestShebang(t *testing.T) {
	for line, want := range map[string]bool{
		"#!/bin/sh":                          true,
		"#!/bin/sh -e":                       true,
		"#! /usr/bin/env zsh":                true,
		"#!/usr/bin/env bash\r":              true,
		"#!/usr/bin/env -S bash -e":          true,
		"#!/usr/bin/env -S A=1 B= bash":      true,
		"#!/usr/bin/env --split-string=dash": true,
		"#!/usr/bin/env -S python3":          false,
		"#!/usr/bin/env python3":             false,
		"#!/bin/shell":                       false,
		"echo '#!/bin/sh'":                   false,
	} {
		got, err := patterns(t.Context(), tree.Files{byShebang: line + "\necho run\n"})
		if err != nil {
			t.Fatal(err)
		}

		if slices.Contains(got, byShebang) != want {
			t.Errorf("a file that starts %q is a script: %t, want %t", line, !want, want)
		}
	}
}

// Importing the package registers the stand-in, which a Files then reads
// through.
func TestPatternsRegistered(t *testing.T) {
	if err := discovery.Unregistered([]string{Patterns}); err != nil {
		t.Error(err)
	}
}

// Importing the package registers the collection, which the engine then
// finds by its name.
func TestRegistered(t *testing.T) {
	d, err := discovery.Collection(Files)
	if err != nil {
		t.Fatal(err)
	}

	if d.Items == nil || d.Find == nil {
		t.Errorf("collection %s has no Items or no Find", Files)
	}
}

// A script whose path means another as a pattern reads itself alone,
// and so does the other.
func TestItemsNamedAsPatterns(t *testing.T) {
	source := tree.Files{
		"bin/[slug].sh": "echo a\n", "bin/s.sh": "echo b\n",
		"bin/[run]": "#!/bin/sh\n", "bin/r": "#!/bin/sh\n",
	}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(source) {
		t.Errorf("items = %q, want one of each of %d files", got, len(source))
	}

	for file, patterns := range got {
		read, err := source.Matching(t.Context(), patterns)
		if err != nil || !slices.Equal(read, []string{file}) {
			t.Errorf("%s reads %q, %v; want itself alone", file, read, err)
		}
	}
}
