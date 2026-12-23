// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package collection finds the items of a collection a declaration.Files declares
// a check for each item of, such as the Go modules of the workspace or their
// tests, and resolves the sources of the root and of each item. Each
// collection is a discovery.Discovery with Items, which the package that owns
// it registers; this package looks it up by its name.
//
// It rests on declaration, discovery, discovery/directory and tree/directory.
package collection

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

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
// keys, since narrowing a collection to some items narrows only its keys. It
// refuses a collection with no items, which Dagger would report as nothing to
// check and pass, with discovery's refusal of what examined nothing.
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
	if err != nil {
		return nil, nil, err
	}

	found, err := d.Items(ctx, treedirectory.Tree{Directory: root})
	if err != nil {
		return nil, nil, err
	}

	if len(found) == 0 {
		return nil, nil, &discovery.ExaminedNothingError{StandIns: []string{f.Collection}}
	}

	return slices.Sorted(maps.Keys(found)), root, nil
}

// Source returns the files the item key of the collection f declares
// a check for each item of reads, from root, as Root returns it: f's
// Inputs and the item's own.
func Source(
	ctx context.Context, root *core.Directory, f declaration.Files, key string,
) (*core.Directory, error) {
	found, err := Find(ctx, root, f.Collection)
	if err != nil {
		return nil, err
	}

	patterns, ok := found[key]
	if !ok {
		return nil, fmt.Errorf("no item of %s is keyed %s", f.Collection, key)
	}

	return root.Filter(core.DirectoryFilterOpts{Include: slices.Concat(f.Inputs, patterns)}), nil
}
