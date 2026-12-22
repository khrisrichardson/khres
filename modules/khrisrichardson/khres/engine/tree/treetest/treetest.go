// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package treetest holds every implementation of the tree package's ports to
// the same results, so a tree held in memory can stand in for Dagger's in a
// test only as far as the two agree. Run it against each implementation.
//
// It rests on tree.
package treetest

import (
	"context"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Build returns the change from the files of from to those of to, each by its
// slash-separated path, in the implementation under test.
type Build func(t *testing.T, from, to map[string]string) tree.Changes

// Paths the cases name more than once.
const (
	goMod       = "go.mod"
	nestedGoMod = "a/go.mod"
	source      = "a/b/c.go"
	edited      = "edit.txt"
	generated   = "m/internal/dagger/dagger.gen.go"
	newDir      = "new/dir/"
	added       = "new/dir/y.txt"
)

// goModLines, nestedGoModLines and sourceLines are what goMod, nestedGoMod
// and source hold in both trees, each one line.
const (
	goModLines       = "module m\n"
	nestedGoModLines = "module m/a\n"
	sourceLines      = "package b\n"
)

// from and to are the trees every case reads.
var (
	from = map[string]string{
		goMod: goModLines, nestedGoMod: nestedGoModLines, source: sourceLines,
		"keep.txt": "1", edited: "1", "gone/x.txt": "1", "m/x.go": "1",
	}
	to = map[string]string{
		goMod: goModLines, nestedGoMod: nestedGoModLines, source: sourceLines,
		"keep.txt": "1", edited: "2", added: "1", "m/x.go": "1",
		generated: "1",
	}
)

// Run runs every case against the implementation build makes.
func Run(t *testing.T, build Build) {
	t.Helper()

	changes := build(t, from, to)
	ctx := t.Context()

	t.Run("exists", func(t *testing.T) {
		for name, want := range map[string]bool{
			source: true, "a/b": true, "a": true, "x": false, "a/x.go": false,
		} {
			got, err := changes.After().Exists(ctx, name)
			if err != nil || got != want {
				t.Errorf("Exists(%q) = %v, %v; want %v", name, got, err, want)
			}
		}
	})

	t.Run("contents", func(t *testing.T) {
		got, err := changes.After().Contents(ctx, edited)
		if err != nil || got != "2" {
			t.Errorf("Contents(edit.txt) = %q, %v; want 2", got, err)
		}
	})

	t.Run("glob", func(t *testing.T) {
		for pattern, want := range map[string][]string{
			"**/go.mod": {nestedGoMod, goMod},
			"a/*":       {"a/b/", nestedGoMod},
			"*.md":      nil,
			"new/**":    {newDir, added},
		} {
			equal(t, "Glob("+pattern+")", want)(changes.After().Glob(ctx, pattern))
		}
	})

	t.Run("matching", func(t *testing.T) {
		equal(t, "Matching(a)", []string{source, nestedGoMod})(
			changes.After().Matching(ctx, []string{"a"}))
	})

	t.Run("search", func(t *testing.T) {
		for _, c := range []struct {
			pattern string
			globs   []string
			want    []tree.Match
		}{
			{"^module ", []string{"**/go.mod"}, []tree.Match{
				{File: nestedGoMod, Lines: nestedGoModLines}, {File: goMod, Lines: goModLines},
			}},
			{"b$", nil, []tree.Match{{File: source, Lines: sourceLines}}},
			{"^2", []string{"*.txt"}, []tree.Match{{File: edited, Lines: "2\n"}}},
			{"^x", nil, nil},
		} {
			got, err := changes.After().Search(ctx, c.pattern, c.globs)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("Search(%q, %q) = %v, %v; want %v", c.pattern, c.globs, got, err, c.want)
			}
		}
	})

	t.Run("changed", func(t *testing.T) {
		changed(ctx, t, changes)
	})
}

func changed(ctx context.Context, t *testing.T, changes tree.Changes) {
	t.Helper()

	equal(t, "Changed(everything)", []string{
		edited, "gone/", "gone/x.txt", "m/internal/", "m/internal/dagger/",
		generated, "new/", newDir, added,
	})(changes.Changed(ctx, nil, nil))

	// An excluded file leaves the directories that held it.
	equal(t, "Changed(excluding)", []string{"m/internal/", "m/internal/dagger/"})(
		changes.Changed(ctx, nil, []string{generated, "new", "gone", edited}))

	// Included files bring the directories that hold them.
	equal(t, "Changed(including)", []string{"new/", newDir, added})(
		changes.Changed(ctx, []string{added}, nil))
}

// equal returns a function that fails t unless it is given want and no error.
func equal(t *testing.T, call string, want []string) func([]string, error) {
	t.Helper()

	return func(got []string, err error) {
		t.Helper()

		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s = %q, %v; want %q", call, got, err, want)
		}
	}
}
