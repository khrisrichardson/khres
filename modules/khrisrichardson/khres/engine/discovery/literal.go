// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// globCharacters are the characters that make a pattern a glob, which may
// match any number of paths.
const globCharacters = "*?[{"

// Literal reports whether pattern names one path of the workspace, a file or
// a directory: it is no glob, and no stand-in, whatever a Discovery finds, and does
// not leave out what it names, as one with a leading ! does. A character that
// a backslash escapes, as tree.Exactly escapes a path's, makes it no glob.
func Literal(pattern string) bool {
	return pattern != "" && !strings.HasPrefix(pattern, "!") &&
		!strings.ContainsAny(tree.Unescaped(pattern), globCharacters) &&
		!standInPattern.MatchString(pattern)
}

// A MissingPathError is a literal Path the declaration Name names that is not
// there.
type MissingPathError struct {
	Name, Path string
}

// Error says that m's declaration names its path, which is not there.
func (m MissingPathError) Error() string {
	return fmt.Sprintf("%s names %s, which is not there", m.Name, m.Path)
}

// Unmatched returns each literal path a declaration names, sorted, and each of
// them that is not in source: a path among what it reads, or the path of the
// files that mark the directories an output is in. It is the static half of
// Resolve's refusal of what examines nothing: a move or a rename that leaves
// such a path behind fails the change that makes it, naming each declaration,
// by its name in declared, and each path of it that is gone. A glob may match
// nothing in one workspace and something in another, and what a stand-in
// finds is Resolve's to judge, so neither is held to it; nor is what an output
// writes, which a generator may yet write, or a Cleanup remove. Its error is
// why it could not look.
func Unmatched(
	ctx context.Context, source tree.Tree, declared map[string]model.Files,
) (named []string, missing []MissingPathError, err error) {
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		f := declared[name]

		paths := slices.Clone(f.Inputs)
		for _, o := range f.Outputs {
			paths = append(paths, o.Beside)
		}

		paths = slices.DeleteFunc(paths, func(p string) bool { return !Literal(p) })
		paths = tree.EachPlain(paths)
		slices.Sort(paths)

		for _, p := range slices.Compact(paths) {
			found, err := source.Exists(ctx, p)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %s: %w", name, p, err)
			}

			named = append(named, p)

			if !found {
				missing = append(missing, MissingPathError{name, p})
			}
		}
	}

	slices.Sort(named)

	return slices.Compact(named), missing, nil
}
