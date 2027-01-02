// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package tree defines what the engine's model reads of a file tree and of a
// change to one, with no Dagger in it: the model is plain Go over these ports,
// and tree/directory adapts Dagger's Directory and Changeset to them.
//
// FS and Diff implement the ports once, over io/fs: os.DirFS reads the host's
// files, and Files holds a tree in memory, for tests and for any caller with
// the files at hand. They match paths with moby/patternmatcher, which Dagger's
// own matcher is forked from, matching each path as Dagger's Directory.glob
// does. treetest holds every implementation to the same results.
//
// Edits are what a generator does to a tree, for each implementation to make.
package tree

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/moby/patternmatcher"
)

// Tree is a file tree as the model reads it.
type Tree interface {
	// Exists reports whether a file or directory is at name, which Contents reads
	// the same way: a path from the tree's root, with or without a slash at either
	// end.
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
	// Search returns each line that pattern, a regular expression, matches,
	// of the files globs match as Matching matches them, or of every file
	// when there are none: a Match a line, sorted by file and then by line.
	Search(ctx context.Context, pattern string, globs []string) ([]Match, error)
}

// A Holder is a Tree that finds the files with a line that a search matches at less cost than
// Search finds the lines.
type Holder interface {
	// Holding returns the files that Search returns a line of, sorted, each once.
	Holding(ctx context.Context, pattern string, globs []string) ([]string, error)
}

// Holding returns the files of source, sorted, that have a line that pattern matches, of those
// that globs match: each file that Search returns a line of, once. Ask for these where the
// lines themselves aren't read: a pattern may match many lines of a file, and a Holder sends
// none of them.
func Holding(
	ctx context.Context, source Tree, pattern string, globs []string,
) ([]string, error) {
	if holder, ok := source.(Holder); ok {
		return holder.Holding(ctx, pattern, globs)
	}

	matches, err := source.Search(ctx, pattern, globs)
	if err != nil {
		return nil, err
	}

	files := make([]string, len(matches))
	for i, m := range matches {
		files[i] = m.File
	}

	return slices.Compact(files), nil
}

// A Match is a line of a file that a search matches.
type Match struct {
	// File is the file's path.
	File string
	// Lines is the line, ending in a newline even where the file's last line
	// has none.
	Lines string
}

// Changes are a change from one tree to another.
type Changes interface {
	// Before and After are the trees the change is from and to.
	Before() Tree
	After() Tree
	// Changed returns the paths the change adds, modifies or removes, sorted,
	// of the files include matches (every file when include is empty) and
	// exclude does not. A directory the change adds or removes whole is listed
	// too, with a trailing slash and beside what it holds, as Select keeps it.
	Changed(ctx context.Context, include, exclude []string) ([]string, error)
}

// FS is a tree read through io/fs, by slash-separated paths: os.DirFS for a
// directory on the host, Files for one held in memory. Unlike Files, an
// fs.FS may hold empty directories, as Dagger's Directory may.
type FS struct {
	FS fs.FS
}

// Exists reports whether a file or directory is at name; nothing is at "".
func (t FS) Exists(_ context.Context, name string) (bool, error) {
	if name == "" {
		return false, nil
	}

	_, err := fs.Stat(open(t.FS), within(name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("stat %s: %w", name, err)
	}

	return true, nil
}

// Contents returns the file at name; a directory is an error.
func (t FS) Contents(_ context.Context, name string) (string, error) {
	data, err := fs.ReadFile(open(t.FS), within(name))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}

	return string(data), nil
}

// within returns name as an fs.FS takes it. As Dagger's Directory does, it takes name
// from the tree's root, whether or not it begins with a slash, and leaves out a slash
// at its end, even a file's; no .. leads above the root.
func within(name string) string {
	return cmp.Or(strings.TrimPrefix(path.Clean("/"+name), "/"), ".")
}

// Glob returns the files and directories that pattern matches, sorted, each
// directory with a trailing slash.
func (t FS) Glob(_ context.Context, pattern string) ([]string, error) {
	pm, err := patternmatcher.New([]string{pattern})
	if err != nil {
		return nil, fmt.Errorf("glob %s: %w", pattern, err)
	}

	files, dirs, err := entries(open(t.FS))
	if err != nil {
		return nil, err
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

	for _, name := range files {
		if err := match(name, ""); err != nil {
			return nil, err
		}
	}

	for dir := range dirs {
		if err := match(dir, "/"); err != nil {
			return nil, err
		}
	}

	slices.Sort(found)

	return found, nil
}

// Matching returns the files that patterns match as include patterns, sorted.
func (t FS) Matching(_ context.Context, patterns []string) ([]string, error) {
	kept, err := matching(open(t.FS), patterns)
	if err != nil {
		return nil, err
	}

	slices.Sort(kept)

	return kept, nil
}

// Search returns each line of the files globs match that pattern matches,
// sorted by file and then by line.
func (t FS) Search(ctx context.Context, pattern string, globs []string) ([]Match, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("search for %s: %w", pattern, err)
	}

	var files []string
	if len(globs) == 0 {
		files, _, err = entries(open(t.FS))
		slices.Sort(files)
	} else {
		files, err = t.Matching(ctx, globs)
	}

	if err != nil {
		return nil, err
	}

	var found []Match

	for _, name := range files {
		contents, err := t.Contents(ctx, name)
		if err != nil {
			return nil, err
		}

		for line := range strings.Lines(contents) {
			if re.MatchString(strings.TrimSuffix(line, "\n")) {
				found = append(found, Match{File: name, Lines: strings.TrimSuffix(line, "\n") + "\n"})
			}
		}
	}

	return found, nil
}

// entries returns the files and the directories of fsys, at any depth.
func entries(fsys fs.FS) (files []string, dirs map[string]bool, err error) {
	dirs = map[string]bool{}

	err = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, walkErr error) error {
		switch {
		case walkErr != nil:
			return walkErr
		case name == ".":
		case d.IsDir():
			dirs[name] = true
		default:
			files = append(files, name)
		}

		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("walk: %w", err)
	}

	return files, dirs, nil
}

// matching returns the files of fsys that include matches, each where it or a
// directory above it does, or all of them when it is empty.
func matching(fsys fs.FS, include []string) ([]string, error) {
	in, err := compile(include, true)
	if err != nil {
		return nil, err
	}

	files, _, err := entries(fsys)
	if err != nil {
		return nil, err
	}

	var kept []string

	for _, name := range files {
		ok, err := in.matches(name)
		if err != nil {
			return nil, err
		}

		if ok {
			kept = append(kept, name)
		}
	}

	return kept, nil
}

// keeps reports whether include matches name and exclude does not.
func keeps(name string, include, exclude *matcher) (bool, error) {
	in, err := include.matches(name)
	if err != nil {
		return false, err
	}

	out, err := exclude.matches(name)
	if err != nil {
		return false, err
	}

	return in && !out, nil
}

// special matches the characters an include or exclude pattern gives a meaning.
var special = regexp.MustCompile(`[]*?[\\^!]`)

// Exactly returns the include or exclude pattern that matches name and no other
// file, whatever characters name holds but a space at either end, which a
// pattern can't.
func Exactly(name string) string {
	return special.ReplaceAllString(name, `\$0`)
}

// EachExactly returns, for each of names, the pattern Exactly returns.
func EachExactly(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = Exactly(name)
	}

	return out
}

// escaped matches a character that a backslash before it gives no meaning in a pattern.
var escaped = regexp.MustCompile(`\\(.)`)

// Plain returns the path that pattern matches, given a pattern Exactly returned. Of any
// other pattern it returns the text with each escaped character as itself.
func Plain(pattern string) string {
	return escaped.ReplaceAllString(pattern, "$1")
}

// EachPlain returns, for each of patterns, the path Plain returns.
func EachPlain(patterns []string) []string {
	out := make([]string, len(patterns))
	for i, pattern := range patterns {
		out[i] = Plain(pattern)
	}

	return out
}

// Unescaped returns pattern without the characters a backslash escapes: what is left
// holds a character with a meaning only where the pattern gives it one.
func Unescaped(pattern string) string {
	return escaped.ReplaceAllString(pattern, "")
}

// AtOrUnder reports whether name, a path or a pattern of paths, lies at or
// under what one of patterns matches, as a tree's include and exclude patterns
// match a file: by the file or by a directory above it.
func AtOrUnder(name string, patterns []string) (bool, error) {
	m, err := compile(patterns, false)
	if err != nil {
		return false, err
	}

	return m.matches(name)
}

// matcher matches paths by patterns, each compiled once for all of them.
type matcher struct {
	// patterns is nil when there are none, and empty is then what every path gets.
	patterns *patternmatcher.PatternMatcher
	empty    bool
}

// compile returns the matcher of patterns, which matches every path, or none, as
// empty says, when there are none. A malformed pattern is an error.
func compile(patterns []string, empty bool) (*matcher, error) {
	if len(patterns) == 0 {
		return &matcher{empty: empty}, nil
	}

	pm, err := patternmatcher.New(patterns)
	if err != nil {
		return nil, fmt.Errorf("match %q: %w", patterns, err)
	}

	return &matcher{patterns: pm}, nil
}

// matches reports whether the patterns match name or a directory above it. The
// tree's root, ".", they never do.
func (m *matcher) matches(name string) (bool, error) {
	if m.patterns == nil {
		return m.empty, nil
	}

	name = path.Clean(name)
	if name == "." {
		return false, nil
	}

	ok, err := m.patterns.MatchesOrParentMatches(name)
	if err != nil {
		return false, fmt.Errorf("match %s: %w", name, err)
	}

	return ok, nil
}

// Diff is a change between two trees read through io/fs.
type Diff struct {
	From, To fs.FS
}

// Before returns the tree the change is from.
func (d Diff) Before() Tree { return FS{FS: d.From} }

// After returns the tree the change is to.
func (d Diff) After() Tree { return FS{FS: d.To} }

// Changed returns what the change adds, modifies or removes, as Changes says.
func (d Diff) Changed(_ context.Context, include, exclude []string) ([]string, error) {
	all, err := d.paths()
	if err != nil {
		return nil, err
	}

	return Select(all, include, exclude)
}

// paths returns every path the change adds, modifies or removes, each
// directory with a trailing slash.
func (d Diff) paths() ([]string, error) {
	from, to := open(d.From), open(d.To)

	fromFiles, fromDirs, err := entries(from)
	if err != nil {
		return nil, err
	}

	toFiles, toDirs, err := entries(to)
	if err != nil {
		return nil, err
	}

	was := map[string]bool{}
	for _, name := range fromFiles {
		was[name] = true
	}

	var changed []string

	for _, name := range toFiles {
		if !was[name] {
			changed = append(changed, name)

			continue
		}

		delete(was, name)

		same, err := equal(from, to, name)
		if err != nil {
			return nil, err
		}

		if !same {
			changed = append(changed, name)
		}
	}

	for name := range was {
		changed = append(changed, name)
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

	return changed, nil
}

// Select returns those of changed, every path a change adds, modifies or
// removes, each directory with a trailing slash, that Changes.Changed keeps for
// include and exclude, sorted: each file include matches, or all when it is
// empty, that exclude does not, and each directory exclude does not match that
// include matches or that holds such a file. A directory whose files exclude
// drops stays.
func Select(changed, include, exclude []string) ([]string, error) {
	// A malformed pattern is an error, though nothing changed.
	in, err := compile(include, true)
	if err != nil {
		return nil, err
	}

	out, err := compile(exclude, false)
	if err != nil {
		return nil, err
	}

	var kept, dirs []string

	held := map[string]bool{}

	for _, name := range changed {
		if dir, isDir := strings.CutSuffix(name, "/"); isDir {
			dirs = append(dirs, dir)

			continue
		}

		ok, err := keeps(name, in, out)
		if err != nil {
			return nil, err
		}

		if !ok {
			continue
		}

		kept = append(kept, name)

		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			held[dir] = true
		}
	}

	for _, dir := range dirs {
		// One that holds a file kept is included as that file is.
		of := in
		if held[dir] {
			of = &matcher{empty: true}
		}

		ok, err := keeps(dir, of, out)
		if err != nil {
			return nil, err
		}

		if ok {
			kept = append(kept, dir+"/")
		}
	}

	slices.Sort(kept)

	return slices.Compact(kept), nil
}

// executable is the bits of a file's mode any of which lets it be run.
const executable fs.FileMode = 0o111

// equal reports whether the file at name is the same in a and b: its contents,
// whether it may be run, and, for a symbolic link, what it points to, whatever
// is there.
func equal(a, b fs.FS, name string) (bool, error) {
	before, err := fs.Lstat(a, name)
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", name, err)
	}

	after, err := fs.Lstat(b, name)
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", name, err)
	}

	if before.Mode().Type() != after.Mode().Type() {
		return false, nil
	}

	if before.Mode().Type() == fs.ModeSymlink {
		return equalLinks(a, b, name)
	}

	if (before.Mode()&executable == 0) != (after.Mode()&executable == 0) {
		return false, nil
	}

	was, err := fs.ReadFile(a, name)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}

	is, err := fs.ReadFile(b, name)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}

	return bytes.Equal(was, is), nil
}

// equalLinks reports whether the symbolic link at name points to the same in a
// and b.
func equalLinks(a, b fs.FS, name string) (bool, error) {
	was, err := fs.ReadLink(a, name)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}

	is, err := fs.ReadLink(b, name)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}

	return was == is, nil
}

// Files is a tree held in memory: each file's contents by its slash-separated
// path, with directories implied by the files in them. It is an fs.FS, and a
// Tree as FS reads it.
type Files map[string]string

// Open opens name, as fs.FS does.
func (f Files) Open(name string) (fs.File, error) {
	return f.fs().Open(name)
}

// Exists reports whether name is a file of f or a directory holding one.
func (f Files) Exists(ctx context.Context, name string) (bool, error) {
	return FS{FS: f}.Exists(ctx, name)
}

// Contents returns the file at name.
func (f Files) Contents(ctx context.Context, name string) (string, error) {
	return FS{FS: f}.Contents(ctx, name)
}

// Glob returns the files and directories of f that pattern matches, as FS does.
func (f Files) Glob(ctx context.Context, pattern string) ([]string, error) {
	return FS{FS: f}.Glob(ctx, pattern)
}

// Matching returns the files of f that patterns match, as FS does.
func (f Files) Matching(ctx context.Context, patterns []string) ([]string, error) {
	return FS{FS: f}.Matching(ctx, patterns)
}

// Search returns each line of the files of f that pattern matches, as FS does.
func (f Files) Search(ctx context.Context, pattern string, globs []string) ([]Match, error) {
	return FS{FS: f}.Search(ctx, pattern, globs)
}

// open returns fsys to read, converting Files once rather than on every
// file it opens.
func open(fsys fs.FS) fs.FS {
	if f, ok := fsys.(Files); ok {
		return f.fs()
	}

	return fsys
}

// String lists the files of f, for test failures.
func (f Files) String() string {
	return "{" + strings.Join(slices.Sorted(maps.Keys(f)), " ") + "}"
}

// fs returns f as an fs.FS, its directories implied by its files.
func (f Files) fs() fstest.MapFS {
	m := make(fstest.MapFS, len(f))
	for name, contents := range f {
		m[name] = &fstest.MapFile{Data: []byte(contents)}
	}

	return m
}
