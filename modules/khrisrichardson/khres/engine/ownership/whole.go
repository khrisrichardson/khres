// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Whole returns the files of source that a generator of g writes all of, sorted. Those are the
// files that may be marked generated: no hand writes anything in them.
func (g Declarations) Whole(ctx context.Context, source tree.Tree) ([]string, error) {
	var written []string

	for _, name := range slices.Sorted(maps.Keys(g)) {
		resolved, err := Resolve(ctx, g[name].Outputs, source)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		for i := range resolved {
			if writesWhole(&resolved[i]) {
				written = append(written, resolved[i].Paths...)
			}
		}
	}

	// No pattern would match every file.
	if len(written) == 0 {
		return nil, nil
	}

	return source.Matching(ctx, written)
}

// writesWhole reports whether o writes all that the files it names hold: alone, or with a
// normalizer's part, which owns all of a file that no other output owns, such as go mod tidy's
// checksums. A part that owns only some values, such as the keys of a TOML file or regions
// between markers, leaves the rest to a hand. A formatter's Layout, which every file may carry,
// writes no content, nor does an output that only creates or removes a file, or a floor, which
// only raises what another owns.
func writesWhole(o *model.Output) bool {
	if o.Kind == model.Exclusive {
		return true
	}

	return !o.Floor && !o.Part.Lifecycle() && o.Part.Normalizes() &&
		o.Part.String() != model.Layout().String()
}
