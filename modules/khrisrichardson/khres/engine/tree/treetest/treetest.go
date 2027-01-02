// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package treetest holds every implementation of the tree package's ports to
// the same results, so a tree held in memory can stand in for Dagger's in a
// test only as far as the two agree. Run holds one that a Go test can make to
// them, with Judge, which a check of Dagger's own trees calls. EditCases are
// the rules every implementation of tree.Edits holds to.
//
// It rests on tree.
package treetest

import (
	"context"
	"fmt"
	"maps"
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
	newTop      = "new"
	newDir      = "new/dir/"
	added       = "new/dir/y.txt"
	gone        = "gone/"
	goneFile    = "gone/x.txt"
	goneDeep    = "gone/a [b]/"
	goneDeeper  = "gone/a [b]/y.txt"
	beside      = "m/fresh.txt"
	nestedEdit  = "a/edit.txt"
	braced      = "{a}/edit.txt"
	slug        = "[a]/edit.txt"

	// keptFile holds two lines that are alike.
	keptFile = "keep.txt"
)

// goModLines, nestedGoModLines and sourceLines are what goMod, nestedGoMod
// and source hold in both trees, each one line.
const (
	goModLines       = "module m\n"
	nestedGoModLines = "module m/a\n"
	sourceLines      = "package b\n"
)

// from and to are the trees the change is between.
var (
	from = map[string]string{
		goMod: goModLines, nestedGoMod: nestedGoModLines, source: sourceLines,
		nestedEdit: "2", braced: "2", slug: "2",
		keptFile: "1\n1", edited: "1", goneFile: "1", goneDeeper: "1", "m/x.go": "1",
	}
	to = map[string]string{
		goMod: goModLines, nestedGoMod: nestedGoModLines, source: sourceLines,
		nestedEdit: "2", braced: "2", slug: "2",
		keptFile: "1\n1", edited: "2", added: "1", "m/x.go": "1",
		generated: "1", beside: "1",
	}
)

// Run checks the implementation build makes, and fails t for each thing wrong.
func Run(t *testing.T, build Build) {
	t.Helper()

	for _, wrong := range Judge(t.Context(), build(t, from, to)) {
		t.Error(wrong)
	}
}

// Trees returns the files of the two trees Judge reads the change between, for
// an implementation that no Go test can make.
func Trees() (before, after map[string]string) { return maps.Clone(from), maps.Clone(to) }

// Judge returns what is wrong with changes, an implementation's change between
// the files Trees returns, or nothing.
func Judge(ctx context.Context, changes tree.Changes) []string {
	var j judge

	after := changes.After()

	for name, want := range map[string]bool{
		source: true, "a/b": true, "a": true, "x": false, "a/x.go": false,
		".": true, "": false, "a/": true, "./a": true, "/a": true, "a//b": true,
		"x/": false, "../x": false, "a/b/../../x": false,
		goMod + "/": true, "../" + goMod: true, "a/../" + goMod: true,
	} {
		if got, err := after.Exists(ctx, name); err != nil || got != want {
			j.wrongf("Exists(%q) = %v, %v; want %v", name, got, err, want)
		}
	}

	if got, err := after.Contents(ctx, edited); err != nil || got != "2" {
		j.wrongf("Contents(%s) = %q, %v; want 2", edited, got, err)
	}

	for _, name := range []string{
		goMod + "/", "./" + goMod, "/" + goMod, "../" + goMod, "a//../" + goMod,
	} {
		if got, err := after.Contents(ctx, name); err != nil || got != goModLines {
			j.wrongf("Contents(%s) = %q, %v; want %q", name, got, err, goModLines)
		}
	}

	for _, name := range []string{"a", "x", ""} {
		if got, err := after.Contents(ctx, name); err == nil {
			j.wrongf("Contents(%q) = %q; want an error", name, got)
		}
	}

	for pattern, want := range map[string][]string{
		"**/go.mod": {nestedGoMod, goMod},
		"a/*":       {"a/b/", nestedEdit, nestedGoMod},
		"*.md":      nil,
		"new/**":    {newDir, added},
	} {
		j.equal("Glob("+pattern+")", want)(after.Glob(ctx, pattern))
	}

	j.equal("Matching(a)", []string{source, nestedEdit, nestedGoMod})(
		after.Matching(ctx, []string{"a"}))
	j.search(ctx, after)
	j.changed(ctx, changes)

	slices.Sort(j)

	return j
}

// judge is what is wrong with an implementation, so far.
type judge []string

// wrongf adds what is wrong, as fmt.Sprintf formats it.
func (j *judge) wrongf(format string, args ...any) { *j = append(*j, fmt.Sprintf(format, args...)) }

func (j *judge) search(ctx context.Context, after tree.Tree) {
	const two = "^2"

	for _, c := range []struct {
		pattern string
		globs   []string
		want    []tree.Match
	}{
		{"^module ", []string{"**/go.mod"}, []tree.Match{
			{File: nestedGoMod, Lines: nestedGoModLines}, {File: goMod, Lines: goModLines},
		}},
		// Two lines of a file are two matches, in one file.
		{"^1", []string{keptFile}, []tree.Match{
			{File: keptFile, Lines: "1\n"}, {File: keptFile, Lines: "1\n"},
		}},
		{"b$", nil, []tree.Match{{File: source, Lines: sourceLines}}},
		{two, []string{"*.txt"}, []tree.Match{{File: edited, Lines: "2\n"}}},
		{"^x", nil, nil},
		// A file's name is that file's alone, and not one's below it.
		{two, []string{edited}, twos(edited)},
		{two, tree.EachExactly([]string{braced, slug}), twos(slug, braced)},
		// Braces stand for themselves, as in every other pattern of a tree.
		{two, []string{"{a}/*.txt"}, twos(braced)},
		{two, []string{"{edit,keep}.txt"}, nil},
		// A directory brings what it holds, and one left out takes it away.
		{two, []string{"a"}, twos(nestedEdit)},
		{two, []string{"*"}, twos(slug, nestedEdit, edited, braced)},
		{two, []string{""}, nil},
		{two, []string{"**", "!a"}, twos(slug, edited, braced)},
		// Within a name ** crosses a slash, ! is a character, and no path starts with a slash.
		{two, []string{"**t.txt"}, twos(slug, nestedEdit, edited, braced)},
		{two, []string{"a**edit.txt"}, twos(nestedEdit)},
		{two, []string{"[!x]dit.txt"}, nil},
		{two, []string{"/a"}, nil},
		{two, []string{"**/*.txt", "!a", nestedEdit}, twos(slug, nestedEdit, edited, braced)},
	} {
		got, err := after.Search(ctx, c.pattern, c.globs)
		if err != nil || !slices.Equal(got, c.want) {
			j.wrongf("Search(%q, %q) = %v, %v; want %v", c.pattern, c.globs, got, err, c.want)
		}

		j.equal(fmt.Sprintf("Holding(%q, %q)", c.pattern, c.globs), filesOf(c.want))(
			tree.Holding(ctx, after, c.pattern, c.globs))
	}
}

// filesOf returns the files that matches, which are sorted, are in, each once.
func filesOf(matches []tree.Match) []string {
	files := make([]string, len(matches))
	for i, m := range matches {
		files[i] = m.File
	}

	return slices.Compact(files)
}

// twos returns a match of the line "2" in each of files.
func twos(files ...string) []tree.Match {
	out := make([]tree.Match, len(files))
	for i, file := range files {
		out[i] = tree.Match{File: file, Lines: "2\n"}
	}

	return out
}

func (j *judge) changed(ctx context.Context, changes tree.Changes) {
	j.equal("Changed(everything)", []string{
		edited, gone, goneDeep, goneDeeper, goneFile, beside,
		"m/internal/", "m/internal/dagger/",
		generated, "new/", newDir, added,
	})(changes.Changed(ctx, nil, nil))

	// An excluded file leaves the directories that held it.
	j.equal("Changed(excluding)", []string{"m/internal/", "m/internal/dagger/"})(
		changes.Changed(ctx, nil, []string{generated, beside, newTop, "gone", edited}))

	// A directory removed whole brings what it held, but what is excluded.
	j.equal("Changed(excluding a removed file)", []string{gone, goneDeep, goneDeeper})(
		changes.Changed(ctx, nil, []string{"m", generated, newTop, goneFile, edited}))
	j.equal("Changed(including a removed file)", []string{gone, goneFile})(
		changes.Changed(ctx, []string{goneFile}, nil))
	j.equal("Changed(excluding all a removed directory held)", []string{gone, goneDeep})(
		changes.Changed(ctx, nil, []string{"m", newTop, goneFile, "**/y.txt", edited}))

	// A directory in both trees is no change, whichever of its files is kept.
	j.equal("Changed(including one beside another)", []string{beside})(
		changes.Changed(ctx, []string{beside}, nil))

	// Included files bring the directories that hold them.
	j.equal("Changed(including)", []string{"new/", newDir, added})(
		changes.Changed(ctx, []string{added}, nil))
}

// equal returns a function that finds what call returned wrong unless it is
// want and no error.
func (j *judge) equal(call string, want []string) func([]string, error) {
	return func(got []string, err error) {
		if err != nil || !slices.Equal(got, want) {
			j.wrongf("%s = %q, %v; want %q", call, got, err, want)
		}
	}
}
