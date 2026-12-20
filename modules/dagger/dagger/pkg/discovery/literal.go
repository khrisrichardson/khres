// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// globCharacters are the characters that make a pattern a glob, which may
// match any number of paths.
const globCharacters = "*?[{"

// Literal reports whether pattern names one path of the workspace, a file or
// a directory: it is no glob, and no stand-in, whatever a Discovery finds.
func Literal(pattern string) bool {
	return pattern != "" && !strings.ContainsAny(pattern, globCharacters) &&
		!standInPattern.MatchString(pattern)
}

// Unmatched fails when a literal path a declaration names is not in source:
// a path among what it reads, or the path of the files that mark the
// directories an output is in. It is the static half of Resolve's refusal
// of what examines nothing: a move or a rename that leaves such a path behind
// fails the change that makes it, naming each declaration, by its name in
// declared, and each path of it that is gone. A glob may match nothing in one
// workspace and something in another, and what a stand-in finds is Resolve's
// to judge, so neither is held to it; nor is what an output writes, which a
// generator may yet write, or a Cleanup remove.
func Unmatched(ctx context.Context, source tree.Tree, declared map[string]model.Files) error {
	var problems []error

	for _, name := range slices.Sorted(maps.Keys(declared)) {
		f := declared[name]

		paths := slices.Clone(f.Inputs)
		for _, o := range f.Outputs {
			paths = append(paths, o.Beside)
		}

		paths = slices.DeleteFunc(paths, func(p string) bool { return !Literal(p) })
		slices.Sort(paths)

		for _, p := range slices.Compact(paths) {
			found, err := source.Exists(ctx, p)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", name, p, err)
			}

			if !found {
				problems = append(problems, fmt.Errorf("%s names %s, which is not there", name, p))
			}
		}
	}

	return errors.Join(problems...)
}
