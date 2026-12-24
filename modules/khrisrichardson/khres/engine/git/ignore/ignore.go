// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package ignore reads which files .gitignore files ignore, as Git does.
//
// It rests on git/pattern.
package ignore

import (
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/pattern"
)

// File is the name of the file that says which files Git ignores.
const File = ".gitignore"

// Rules are what the .gitignore files of a tree ignore. The zero Rules ignore
// nothing.
type Rules struct{ files []file }

// file is the entries of the .gitignore in dir, which ends in a slash but at
// the root, where it is empty.
type file struct {
	dir     string
	entries []entry
}

// An entry is a line of a .gitignore.
type entry struct {
	matches pattern.Pattern
	// negated is an entry that keeps what it matches, and directory one that
	// matches directories alone.
	negated, directory bool
}

// Add adds the contents of the .gitignore in dir, a path that ends in a slash,
// or is empty at the root. A directory's is added after those above it.
func (r *Rules) Add(dir, contents string) {
	f := file{dir: dir}

	for line := range strings.SplitSeq(strings.TrimPrefix(contents, "\ufeff"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}

		text, negated := strings.CutPrefix(trim(strings.TrimSuffix(line, "\r")), "!")
		text, directory := strings.CutSuffix(text, "/")

		if matches, ok := pattern.Compile(text); ok {
			f.entries = append(f.entries, entry{matches, negated, directory})
		}
	}

	r.files = append(r.files, f)
}

// Ignores reports whether r ignores the file, or the directory, at name. It
// answers for name alone: Git looks for nothing below a directory it ignores,
// so neither should a caller.
func (r *Rules) Ignores(name string, directory bool) bool {
	for _, f := range slices.Backward(r.files) {
		relative, under := strings.CutPrefix(name, f.dir)
		if !under {
			continue
		}

		for _, e := range slices.Backward(f.entries) {
			if (directory || !e.directory) && e.matches.Matches(relative) {
				return !e.negated
			}
		}
	}

	return false
}

// trim returns line without the spaces it ends in, but one a backslash escapes.
func trim(line string) string {
	text := strings.TrimRight(line, " ")

	escapes := len(text) - len(strings.TrimRight(text, `\`))
	if escapes%2 == 1 && len(text) < len(line) {
		return text + " "
	}

	return text
}
