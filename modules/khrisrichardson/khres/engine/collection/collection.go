// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package collection finds the items of a collection a declaration.Files declares
// a check for each item of, such as the Go modules of the workspace or their
// tests, and resolves the sources of the root and of each item. Each
// collection is a discovery.Discovery with Items, which the package that owns
// it registers; this package looks it up by its name.
//
// It rests on declaration, discovery, discovery/directory, tree and
// tree/directory.
package collection

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// Nothing is the key of the one item of a collection that has none, whose
// check could not run and says so. Dagger passes a collection with no items,
// as nothing to check, and lists the items of every collection before it runs
// any check, so a collection that refused to list its own would stop the checks
// of all the others.
const Nothing = "(nothing found)"

// Find returns the items of the collection kind names in dir, as its
// Discovery's Items finds them.
func Find(
	ctx context.Context, dir *core.Directory, kind string,
) (map[string][]string, error) {
	d, err := discovery.Collection(kind)
	if err != nil {
		return nil, err
	}

	return d.Items(ctx, treedirectory.Tree{Directory: dir})
}

// Root returns the keys of the items of the collection f declares a
// check for each item of, found in ws, sorted, and the directory of every
// file an item may read, with f's Inputs: what Source reads an item's
// files from. A collection holds the root, not each item's files beside its
// keys, since narrowing a collection to some items narrows only its keys. A
// collection with no items has the one key Nothing, which Source refuses.
func Root(
	ctx context.Context, ws *core.Workspace, f declaration.Files,
) ([]string, *core.Directory, error) {
	d, err := discovery.Collection(f.Collection)
	if err != nil {
		return nil, nil, err
	}

	root, err := directory.Resolved(
		ctx, ws, declaration.Files{Inputs: slices.Concat(f.Inputs, d.Within)},
	)
	if _, refused := errors.AsType[*discovery.ExaminedNothingError](err); refused {
		return keys(nil), core.NewDirectory(), nil
	}

	if err != nil {
		return nil, nil, err
	}

	found, err := d.Items(ctx, treedirectory.Tree{Directory: root})
	if err != nil {
		return nil, nil, err
	}

	return keys(found), root, nil
}

// keys returns the keys of items, sorted, or Nothing when there are none.
func keys(items map[string][]string) []string {
	if len(items) == 0 {
		return []string{Nothing}
	}

	return slices.Sorted(maps.Keys(items))
}

// Source returns the files the item key of the collection f declares
// a check for each item of reads, from root, as Root returns it: f's
// Inputs, with what each Discovery among them finds in root in place of its
// stand-in, and the item's own. It refuses the key Nothing with discovery's
// refusal of what examined nothing.
func Source(
	ctx context.Context, root *core.Directory, f declaration.Files, key string,
) (*core.Directory, error) {
	include, err := reads(ctx, treedirectory.Tree{Directory: root}, f, key)
	if err != nil {
		return nil, err
	}

	return root.Filter(core.DirectoryFilterOpts{Include: include}), nil
}

// reads returns the patterns of the files in root that the item key of the
// collection f declares a check for each item of reads. A stand-in is no
// pattern of a file, so one left among them would match none.
func reads(
	ctx context.Context, root tree.Tree, f declaration.Files, key string,
) ([]string, error) {
	d, err := discovery.Collection(f.Collection)
	if err != nil {
		return nil, err
	}

	if key == Nothing {
		return nil, &discovery.ExaminedNothingError{StandIns: []string{f.Collection}}
	}

	items, err := d.Items(ctx, root)
	if err != nil {
		return nil, err
	}

	own, ok := items[key]
	if !ok {
		return nil, fmt.Errorf("no item of %s is keyed %s", f.Collection, key)
	}

	found, err := discovery.Discover(ctx, root, f.Inputs)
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
