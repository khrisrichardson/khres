// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package script registers the workspace's shell scripts with the engine's
// discovery: Patterns, a stand-in for every file shfmt -f may take for a
// script, by a shell's extension or a shebang, and Files, the hand-written
// ones as a collection, each script an item a check runs for on its own. It
// states too ShellBlockLanguages, the languages a fenced block of Markdown
// names when it holds a shell script, and reads shfmt's own list of scripts:
// Find, the arguments that print it, and Listed, the paths in it.
//
// It rests on the engine's declaration, discovery, git attributes and tree
// packages, and its finders read a tree.Tree, with no Dagger in it.
package script

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Patterns stands, among the patterns a Files reads, for the workspace's shell
// scripts, as shfmt -f finds them: by a shell's extension, or by a shebang
// that names one.
const Patterns = "shell:scripts"

// Files are the workspace's hand-written shell scripts, each keyed by its
// path: every file shfmt -f may take for one, by a shell's extension or a
// shebang, that .gitattributes does not mark generated. An item reads its own
// file.
const Files = "shell:script-files"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Patterns,
		From:     declaration.AllFiles,
		Find:     patterns,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     []string{Patterns, declaration.AttributesFiles},
		Within:   []string{Patterns, declaration.AttributesFiles},
		Items:    items,
	})
}

// ShellBlockLanguages are the languages a fenced block of Markdown names when
// it holds a shell script.
var ShellBlockLanguages = []string{"bash", "sh", "shell"}

// extensions are the patterns of the files shfmt -f takes for shell scripts by
// their names, as its fileutil package reads them.
var extensions = []string{"**/*.sh", "**/*.bash", "**/*.mksh", "**/*.bats", "**/*.zsh"}

// shebang matches the shebang of a shell script, as shfmt's fileutil package
// reads it: env may split its argument, and set variables, before it names the
// shell. A line that ends as Windows ends one matches too.
const shebang = `^#![ \t]*/(?:usr/)?bin/` +
	`(?:env[ \t]+(?:(?:-S|--split-string=)[ \t]*(?:[A-Za-z_]\w*=\S*[ \t]+)*)?)?` +
	`(?:sh|dash|bash|mksh|bats|zsh)(?:\s|$)`

// first matches a file's first line that is such a shebang.
var first = regexp.MustCompile(shebang)

// patterns returns the patterns of the shell scripts of source: each shell
// extension, and every file whose first line shfmt would read as a shell's
// shebang. On another line it starts a script within the file, as a here-document
// of a Dockerfile may hold one, and the file is none.
func patterns(ctx context.Context, source tree.Tree) ([]string, error) {
	matches, err := source.Search(ctx, shebang, declaration.AllFiles)
	if err != nil {
		return nil, err
	}

	files := make([]string, 0, len(matches))
	for _, m := range matches {
		files = append(files, m.File)
	}

	slices.Sort(files)

	out := slices.Clone(extensions)

	for _, file := range slices.Compact(files) {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read the first line of %s: %w", file, err)
		}

		if line, _, _ := strings.Cut(contents, "\n"); first.MatchString(line) {
			out = append(out, tree.Exactly(file))
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// items returns the hand-written shell scripts of source, each keyed by its
// path and reading only itself: the files patterns finds that .gitattributes
// does not mark generated.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	found, err := patterns(ctx, source)
	if err != nil {
		return nil, err
	}

	files, err := attributes.AuthoredIn(ctx, source, found...)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(files))
	for _, f := range files {
		out[f] = []string{tree.Exactly(f)}
	}

	return out, nil
}
