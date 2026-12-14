// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package tree defines what the engine's model reads of a file tree and of a
// change to one, with no Dagger in it: the model is plain Go over these ports,
// and tree/directory adapts Dagger's Directory and Changeset to them.
//
// Files and Diff are trees held in memory, for tests and for any caller with
// the files at hand. They match paths with moby/patternmatcher, which Dagger's
// own matcher is forked from, matching each path as Dagger's Directory.glob
// does. treetest holds every implementation to the same results.
package tree

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/moby/patternmatcher"
)

// Tree is a file tree as the model reads it.
type Tree interface {
	// Exists reports whether a file or directory is at name.
	Exists(ctx context.Context, name string) (bool, error)
	// Contents returns the file at name.
	Contents(ctx context.Context, name string) (string, error)
	// Glob returns the files and directories that match pattern, sorted, each
	// directory with a trailing slash, as Dagger's Directory.glob returns them.
	Glob(ctx context.Context, pattern string) ([]string, error)
	// Matching returns the files, not directories, that patterns match as
	// include patterns, sorted: a file matches where it or a directory above it
	// does.
	Matching(ctx context.Context, patterns []string) ([]string, error)
}

// Changes are a change from one tree to another.
type Changes interface {
	// Before and After are the trees the change is from and to.
	Before() Tree
	After() Tree
	// Changed returns the paths the change adds, modifies or removes, sorted,
	// of the files include matches (every file when include is empty) and
	// exclude does not. A directory the change adds or removes whole is listed
	// too, with a trailing slash, as Dagger lists it.
	Changed(ctx context.Context, include, exclude []string) ([]string, error)
}

// Files is a tree held in memory: each file's contents by its slash-separated
// path, with directories implied by the files in them.
type Files map[string]string

// Exists reports whether name is a file of f or a directory holding one.
func (f Files) Exists(_ context.Context, name string) (bool, error) {
	if _, ok := f[name]; ok {
		return true, nil
	}

	return f.directories()[name], nil
}

// Contents returns the file at name.
func (f Files) Contents(_ context.Context, name string) (string, error) {
	contents, ok := f[name]
	if !ok {
		return "", fmt.Errorf("%s: no such file", name)
	}

	return contents, nil
}

// Glob returns the files and directories of f that pattern matches, sorted,
// each directory with a trailing slash.
func (f Files) Glob(_ context.Context, pattern string) ([]string, error) {
	pm, err := patternmatcher.New([]string{pattern})
	if err != nil {
		return nil, fmt.Errorf("glob %s: %w", pattern, err)
	}

	var found []string

	match := func(name, suffix string) error {
		// Dagger's Directory.glob matches each path alone, with no directory
		// above it matching for it, as this does with one pattern; its
		// deprecation is about walking a tree level by level, which Glob doesn't.
		ok, err := pm.MatchesUsingParentResult(name, false) //nolint:staticcheck // see above
		if err != nil {
			return fmt.Errorf("glob %s: %w", pattern, err)
		}

		if ok {
			found = append(found, name+suffix)
		}

		return nil
	}

	for name := range f {
		if err := match(name, ""); err != nil {
			return nil, err
		}
	}

	for dir := range f.directories() {
		if err := match(dir, "/"); err != nil {
			return nil, err
		}
	}

	slices.Sort(found)

	return found, nil
}

// Matching returns the files of f that patterns match as include patterns, sorted.
func (f Files) Matching(_ context.Context, patterns []string) ([]string, error) {
	kept, _, err := f.filter(patterns, nil)
	if err != nil {
		return nil, err
	}

	found := names(kept)
	slices.Sort(found)

	return found, nil
}

// directories returns every directory that holds a file of f, at any depth.
func (f Files) directories() map[string]bool {
	dirs := map[string]bool{}

	for name := range f {
		for dir := path.Dir(name); dir != "." && dir != "/"; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}

	return dirs
}

// filter returns the files of f that include matches (all when it is empty)
// and exclude does not, a file matching where it or a directory above it does,
// and the directories that remain: those exclude does not match that include
// matches, or that hold a file kept. Dagger's filter keeps a directory whose
// files it drops, so a change that adds one lists it.
func (f Files) filter(include, exclude []string) (Files, map[string]bool, error) {
	kept := Files{}

	for name, contents := range f {
		ok, err := keeps(name, include, exclude)
		if err != nil {
			return nil, nil, err
		}

		if ok {
			kept[name] = contents
		}
	}

	held := kept.directories()
	dirs := map[string]bool{}

	for dir := range f.directories() {
		ok, err := keeps(dir, include, exclude)
		if err != nil {
			return nil, nil, err
		}

		if held[dir] {
			out, err := matches(dir, exclude, false)
			if err != nil {
				return nil, nil, err
			}

			ok = !out
		}

		if ok {
			dirs[dir] = true
		}
	}

	return kept, dirs, nil
}

// keeps reports whether include matches name (always, when it is empty) and
// exclude does not.
func keeps(name string, include, exclude []string) (bool, error) {
	in, err := matches(name, include, true)
	if err != nil {
		return false, err
	}

	out, err := matches(name, exclude, false)
	if err != nil {
		return false, err
	}

	return in && !out, nil
}

func matches(name string, patterns []string, empty bool) (bool, error) {
	if len(patterns) == 0 {
		return empty, nil
	}

	ok, err := patternmatcher.MatchesOrParentMatches(name, patterns)
	if err != nil {
		return false, fmt.Errorf("match %s: %w", name, err)
	}

	return ok, nil
}

// Diff is a change between two trees held in memory.
type Diff struct {
	From, To Files
}

// Before returns the tree the change is from.
func (d Diff) Before() Tree { return d.From }

// After returns the tree the change is to.
func (d Diff) After() Tree { return d.To }

// Changed returns what the change adds, modifies or removes, as Changes says.
func (d Diff) Changed(_ context.Context, include, exclude []string) ([]string, error) {
	from, fromDirs, err := d.From.filter(include, exclude)
	if err != nil {
		return nil, err
	}

	to, toDirs, err := d.To.filter(include, exclude)
	if err != nil {
		return nil, err
	}

	var changed []string

	for name, contents := range to {
		if was, ok := from[name]; !ok || was != contents {
			changed = append(changed, name)
		}
	}

	for name := range from {
		if _, ok := to[name]; !ok {
			changed = append(changed, name)
		}
	}

	for dir := range toDirs {
		if !fromDirs[dir] {
			changed = append(changed, dir+"/")
		}
	}

	for dir := range fromDirs {
		if !toDirs[dir] {
			changed = append(changed, dir+"/")
		}
	}

	slices.Sort(changed)

	return slices.Compact(changed), nil
}

func names[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	return keys
}

// String lists the files of f, for test failures.
func (f Files) String() string {
	keys := names(f)
	slices.Sort(keys)

	return "{" + strings.Join(keys, " ") + "}"
}
