// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"maps"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// holding reports whether pattern is the stand-in of a Discovery with Holds.
func holding(pattern string) bool {
	d, ok := registry[pattern]

	return ok && d.Holds != nil
}

// Held returns, by the pattern each stands in for, what a reader holds of the
// files that the Discoveries with Holds among reads find in source, which holds
// the workspace's files: each file's part, by its path.
func Held(
	ctx context.Context, source tree.Tree, reads []string,
) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}

	registered := Registered()
	for i := range registered {
		d := &registered[i]
		if d.Holds == nil || !slices.Contains(reads, d.StandsIn) {
			continue
		}

		files, err := d.Find(ctx, source)
		if err != nil {
			return nil, err
		}

		parts, err := d.Holds(ctx, source, tree.EachPlain(files))
		if err != nil {
			return nil, err
		}

		out[d.StandsIn] = parts
	}

	return out, nil
}

// Reheld reports whether a reader of f holds something different in before
// than in after, each as Held returns it for one tree: a file found or no
// longer found, or a part it holds that changed.
func Reheld(f model.Files, before, after map[string]map[string]string) bool {
	for _, r := range f.Inputs {
		if !maps.Equal(before[r], after[r]) {
			return true
		}
	}

	return false
}
