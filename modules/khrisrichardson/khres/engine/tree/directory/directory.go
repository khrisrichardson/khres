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
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"dagger.io/dagger"
	"dagger.io/dagger/core"
	"github.com/dagger/querybuilder"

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

// line is what Search asks for of a line, by the names of a Dagger SearchResult.
type line struct {
	FilePath     string `json:"filePath"`
	LineNumber   int    `json:"lineNumber"`
	MatchedLines string `json:"matchedLines"`
}

// Search returns each line that pattern matches of the files globs match, as
// Dagger's Directory.search finds them, sorted by file and then by line. It
// fails, rather than leave any out, when there are searchLimit or more.
//
// It asks for every line in one request, by the query builder that Dagger's
// client is made of: the client itself asks for the file, the number and the
// text of each line by a request of its own.
func (t Tree) Search(ctx context.Context, pattern string, globs []string) ([]tree.Match, error) {
	lines, err := t.results(ctx, pattern, globs, false)
	if err != nil {
		return nil, err
	}

	out := make([]tree.Match, len(lines))
	for i, l := range lines {
		out[i] = tree.Match{File: l.FilePath, Lines: strings.TrimSuffix(l.MatchedLines, "\n") + "\n"}
	}

	return out, nil
}

// Holding returns the files that Search returns a line of, sorted. It asks for no line: Dagger
// sends the client a span of each field of each result, which the client keeps, and a pattern
// may match thousands of lines.
func (t Tree) Holding(ctx context.Context, pattern string, globs []string) ([]string, error) {
	found, err := t.results(ctx, pattern, globs, true)
	if err != nil {
		return nil, err
	}

	files := make([]string, len(found))
	for i, l := range found {
		files[i] = l.FilePath
	}

	return slices.Compact(files), nil
}

// results returns what Dagger's Directory.search finds, sorted: each line, or, when filesOnly is
// true, the path of each file that has one.
func (t Tree) results(
	ctx context.Context, pattern string, globs []string, filesOnly bool,
) ([]line, error) {
	directory := t.Directory

	if slices.ContainsFunc(globs, odd.MatchString) {
		directory, globs = directory.Filter(core.DirectoryFilterOpts{Include: globs}), nil
	}

	id, err := directory.ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("search for %s: %w", pattern, err)
	}

	fields := []string{"filePath"}
	if !filesOnly {
		fields = append(fields, "lineNumber", "matchedLines")
	}

	var lines []line

	search := querybuilder.Query().Client(dagger.DefaultGraphQLClient()).
		Select("node").Arg("id", id).InlineFragment(directory.XXX_GraphQLType()).
		Select("search").Arg("pattern", pattern).Arg("globs", ripgrep(globs)).
		Arg("limit", searchLimit).Arg("filesOnly", filesOnly).
		SelectMultiple(fields...).Bind(&lines)
	if err := search.Execute(ctx); err != nil {
		return nil, fmt.Errorf("search for %s: %w", pattern, err)
	}

	if len(lines) >= searchLimit {
		return nil, fmt.Errorf("search for %s: %d lines or more match, so some may be left out",
			pattern, searchLimit)
	}

	slices.SortFunc(lines, func(a, b line) int {
		return cmp.Or(strings.Compare(a.FilePath, b.FilePath), cmp.Compare(a.LineNumber, b.LineNumber))
	})

	return lines, nil
}

// odd matches a glob that ripgrep has no form for, or that it may read otherwise
// than Matching: one that leaves files out, since ripgrep never enters a
// directory left out for a file of it that a later glob names; one that starts
// with a slash, which matches nothing; one whose ** is not a whole path element,
// which ripgrep holds to one; and one with [!, which ripgrep takes for "not".
var odd = regexp.MustCompile(`^\s*[!/]|\[!|[^/\s]\*\*|\*\*[^/\s]`)

// brace matches a brace, or a character that is escaped.
var brace = regexp.MustCompile(`\\.|[{}]`)

// ripgrep returns the globs by which ripgrep searches the files that Matching
// returns for globs, none of which is odd. ripgrep takes a glob without a
// slash at any depth, braces for alternatives, and one that matches a directory
// for none of its files.
func ripgrep(globs []string) []string {
	out := make([]string, 0, 2*len(globs))

	for _, glob := range globs {
		anchored := path.Clean("/" + strings.TrimSpace(glob))
		literal := brace.ReplaceAllStringFunc(anchored, func(of string) string {
			if len(of) > 1 {
				return of
			}

			return `\` + of
		})

		out = append(out, literal, literal+"/**")
	}

	return out
}

// Changes adapts a Dagger Changeset to tree.Changes.
type Changes struct{ Changeset *core.Changeset }

// Before returns the tree the change is from.
func (c Changes) Before() tree.Tree { return Tree{Directory: c.Changeset.Before()} }

// After returns the tree the change is to.
func (c Changes) After() tree.Tree { return Tree{Directory: c.Changeset.After()} }

// Changed returns what the change adds, modifies or removes, as tree.Changes
// says. Dagger lists a directory removed whole without what it held, which
// Changed adds.
func (c Changes) Changed(ctx context.Context, include, exclude []string) ([]string, error) {
	var all, removed []string

	for _, list := range []func(context.Context) ([]string, error){
		c.Changeset.AddedPaths, c.Changeset.ModifiedPaths, c.Changeset.RemovedPaths,
	} {
		paths, err := list(ctx)
		if err != nil {
			return nil, fmt.Errorf("list changes: %w", err)
		}

		all = append(all, paths...)
		// The last list is what the change removes.
		removed = paths
	}

	held, err := heldBy(ctx, c.Changeset.Before(), removed)
	if err != nil {
		return nil, err
	}

	return tree.Select(append(all, held...), include, exclude)
}

// heldBy returns the files and directories that each directory among removed,
// which has a trailing slash, holds in before.
func heldBy(ctx context.Context, before *core.Directory, removed []string) ([]string, error) {
	var all []string

	for _, name := range removed {
		dir, isDir := strings.CutSuffix(name, "/")
		if !isDir {
			continue
		}

		held, err := Tree{Directory: before}.Glob(ctx, tree.Exactly(dir)+"/**")
		if err != nil {
			return nil, err
		}

		all = append(all, held...)
	}

	return all, nil
}

// Edit returns the change edits make to d, by the rules tree.Edits states.
//
// Dagger writes through a symbolic link and removes a directory given as a
// file, so Edit makes the change and refuses it when it reaches a file no edit
// names. A link to a file that another edit names is the one it cannot tell.
func Edit(ctx context.Context, d *core.Directory, edits tree.Edits) (*core.Changeset, error) {
	if err := edits.Valid(); err != nil {
		return nil, err
	}

	var removed []string

	for i := range edits {
		if edits[i].Removed {
			removed = append(removed, edits[i].Path)
		}
	}

	out := d
	if len(removed) > 0 {
		out = out.WithoutFiles(removed)
	}

	for i := range edits {
		if !edits[i].Removed {
			out = out.WithNewFile(edits[i].Path, edits[i].Contents)
		}
	}

	cs := out.Changes(d)

	changed, err := Changes{Changeset: cs}.Changed(ctx, nil, nil)
	if err != nil {
		return nil, err
	}

	if err := edits.Named(changed); err != nil {
		return nil, err
	}

	return cs, nil
}

// open is the mode of a directory Of makes, which any user can enter: a tree keeps
// none, and Dagger makes one that only root can.
const open = 0o755

// Of returns from as a Dagger directory: its files, each with its mode, its
// directories and its symbolic links. It fails for a file that is no text, since
// Dagger is given a file's contents as text.
func Of(from fs.FS) (*core.Directory, error) {
	d := core.NewDirectory()

	err := fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		switch kind := entry.Type(); {
		case kind == fs.ModeDir:
			if name != "." {
				d = d.WithNewDirectory(name, core.DirectoryWithNewDirectoryOpts{
					Permissions: open,
				})
			}
		case kind == fs.ModeSymlink:
			target, err := fs.ReadLink(from, name)
			if err != nil {
				return err
			}

			d = d.WithSymlink(target, name)
		case kind.IsRegular():
			info, err := entry.Info()
			if err != nil {
				return err
			}

			contents, err := fs.ReadFile(from, name)
			if err != nil {
				return err
			}

			if !utf8.Valid(contents) {
				return fmt.Errorf("%s is no text", name)
			}

			d = d.WithNewFile(name, string(contents), core.DirectoryWithNewFileOpts{
				Permissions: int(info.Mode().Perm()),
			})
		default:
			return fmt.Errorf("%s is no file, directory or symbolic link", name)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("make a directory of a tree: %w", err)
	}

	return d, nil
}
