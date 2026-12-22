// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toml

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// ModuleDirs returns the directories of the workspace's own Dagger modules,
// sorted, as the dagger.toml of source lists them: a module elsewhere, such as
// one on github.com, is left out. A source with no dagger.toml has none.
// Dagger reads that file to find a module, so it is the one list; a Go module
// path or a file name says nothing Dagger does not.
func ModuleDirs(ctx context.Context, source tree.Tree) ([]string, error) {
	ok, err := source.Exists(ctx, model.Config)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", model.Config, err)
	}

	if !ok {
		return nil, nil
	}

	contents, err := source.Contents(ctx, model.Config)
	if err != nil {
		return nil, err
	}

	modules, err := Modules(contents)
	if err != nil {
		return nil, err
	}

	return slices.Sorted(maps.Values(modules)), nil
}
