// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package krmignore reads a package's .krmignore as kyaml's LocalPackageReader
// does when a KRM function reads the package, with the gitignore matcher kyaml
// reads it with, so whatever looks for what the functions change skips what
// they skip. It imports nothing of Dagger.
package krmignore

import (
	"path"
	"strings"

	gitignore "github.com/monochromegane/go-gitignore"
)

// File is the file, at a package's top level, that names what of the package a
// KRM function leaves alone.
const File = ".krmignore"

// Matcher reports which paths of a package its .krmignore leaves out.
type Matcher struct {
	m gitignore.IgnoreMatcher
}

// New returns the Matcher of a .krmignore whose contents are contents.
func New(contents string) *Matcher {
	return &Matcher{m: gitignore.NewGitIgnoreFromReader("/", strings.NewReader(contents))}
}

// Ignored reports whether file, a slash-separated path from the package's
// top level, is left out: as kyaml walks the package, a directory a pattern
// matches is skipped with all it holds, and a file a pattern matches is skipped
// alone.
func (m *Matcher) Ignored(file string) bool {
	parts := strings.Split(path.Clean(file), "/")
	for n := 1; n < len(parts); n++ {
		if m.m.Match("/"+path.Join(parts[:n]...), true) {
			return true
		}
	}
	return m.m.Match("/"+path.Clean(file), false)
}
