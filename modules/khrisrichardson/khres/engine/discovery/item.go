// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Root returns what finding the items of d, a collection f declares a check for each
// item of, and judging any of them reads: f's Inputs, the files finding the items
// reads, those of what d excludes among them, and every file an item may read. So
// the items found in what Root names are those found in the whole workspace.
func (d *Discovery) Root(f model.Files) model.Files {
	return model.Files{Inputs: slices.Concat(f.Inputs, d.From, d.Within)}
}

// ItemReads returns the patterns of the files in root, which holds what Root names,
// that an item of the collection f declares a check for each item of reads: own, the
// item's, as the collection's Items returns them, and f's Inputs, with what each
// Discovery among them finds in root in place of its stand-in. A stand-in is no
// pattern of a file, so one left among them would match none.
func ItemReads(
	ctx context.Context, root tree.Tree, f model.Files, own []string,
) ([]string, error) {
	found, err := Discover(ctx, root, f.Inputs)
	if err != nil {
		return nil, err
	}

	out := slices.Clone(own)

	for _, input := range f.Inputs {
		if patterns, ok := found[input]; ok {
			out = append(out, patterns...)
		} else {
			out = append(out, input)
		}
	}

	return out, nil
}
