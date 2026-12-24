// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directory adapts Dagger's Directory and Changeset to the tree
// package's ports, so the engine's model reads Dagger's trees without
// importing Dagger itself.
//
// It rests on tree.
package directory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Tree adapts a Dagger Directory to tree.Tree.
type Tree struct{ Directory *core.Directory }

// Exists reports whether a file or directory is at name.
func (t Tree) Exists(ctx context.Context, name string) (bool, error) {
	ok, err := t.Directory.Exists(ctx, name)
	if err != nil {
		return false, fmt.Errorf("check %s: %w", name, err)
	}

	return ok, nil
}

// Contents returns the file at name.
func (t Tree) Contents(ctx context.Context, name string) (string, error) {
	contents, err := t.Directory.File(name).Contents(ctx)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}

	return contents, nil
}

// Glob returns the files and directories that match pattern.
func (t Tree) Glob(ctx context.Context, pattern string) ([]string, error) {
	found, err := t.Directory.Glob(ctx, pattern)
	if err != nil {
		return nil, fmt.Errorf("glob %s: %w", pattern, err)
	}

	slices.Sort(found)

	return found, nil
}

// Matching returns the files that patterns match as include patterns, as
// Dagger's Directory.filter includes them.
func (t Tree) Matching(ctx context.Context, patterns []string) ([]string, error) {
	entries, err := t.Directory.Filter(core.DirectoryFilterOpts{Include: patterns}).Glob(ctx, "**")
	if err != nil {
		return nil, fmt.Errorf("find %v: %w", patterns, err)
	}

	files := slices.DeleteFunc(entries, func(e string) bool { return strings.HasSuffix(e, "/") })
	slices.Sort(files)

	return files, nil
}

// searchLimit is how many lines Search finds at most. Dagger fails a search
// past 2000 lines when it is given no limit, which a pattern common to a large
// workspace's Go files reaches, and cuts one off without a word when it is.
const searchLimit = 100_000

// Search returns each line that pattern matches of the files globs match, as
// Dagger's Directory.search finds them, sorted by file and then by line. It
// fails, rather than leave any out, when there are searchLimit or more.
func (t Tree) Search(ctx context.Context, pattern string, globs []string) ([]tree.Match, error) {
	hits, err := t.Directory.Search(ctx, pattern, core.DirectorySearchOpts{
		Globs: globs, Limit: searchLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("search for %s: %w", pattern, err)
	}

	if len(hits) >= searchLimit {
		return nil, fmt.Errorf("search for %s: %d lines or more match, so some may be left out",
			pattern, searchLimit)
	}

	type line struct {
		match  tree.Match
		number int
	}

	lines := make([]line, 0, len(hits))
	for _, h := range hits {
		file, err := h.FilePath(ctx)
		if err != nil {
			return nil, err
		}

		number, err := h.LineNumber(ctx)
		if err != nil {
			return nil, err
		}

		text, err := h.MatchedLines(ctx)
		if err != nil {
			return nil, err
		}

		match := tree.Match{File: file, Lines: strings.TrimSuffix(text, "\n") + "\n"}
		lines = append(lines, line{match, number})
	}

	slices.SortFunc(lines, func(a, b line) int {
		return cmp.Or(strings.Compare(a.match.File, b.match.File), cmp.Compare(a.number, b.number))
	})

	out := make([]tree.Match, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.match)
	}

	return out, nil
}

// Changes adapts a Dagger Changeset to tree.Changes.
type Changes struct{ Changeset *core.Changeset }

// Before returns the tree the change is from.
func (c Changes) Before() tree.Tree { return Tree{Directory: c.Changeset.Before()} }

// After returns the tree the change is to.
func (c Changes) After() tree.Tree { return Tree{Directory: c.Changeset.After()} }

// Changed returns what the change adds, modifies or removes, as tree.Changes says.
func (c Changes) Changed(ctx context.Context, include, exclude []string) ([]string, error) {
	cs := c.Changeset
	if len(include) > 0 || len(exclude) > 0 {
		cs = cs.Filter(core.ChangesetFilterOpts{Include: include, Exclude: exclude})
	}

	var all []string

	for _, list := range []func(context.Context) ([]string, error){
		cs.AddedPaths, cs.ModifiedPaths, cs.RemovedPaths,
	} {
		paths, err := list(ctx)
		if err != nil {
			return nil, fmt.Errorf("list changes: %w", err)
		}

		all = append(all, paths...)
	}

	slices.Sort(all)

	return slices.Compact(all), nil
}
