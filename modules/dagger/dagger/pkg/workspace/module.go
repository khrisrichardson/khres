// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"dagger.io/dagger/core"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
)

// DaggerModuleDirs returns the directories of the workspace's own Dagger
// modules, sorted, as the dagger.toml of src lists them: a module elsewhere,
// such as one on github.com, is left out. A src with no dagger.toml has none.
// Dagger reads that file to find a module, so it is the one list; a Go module
// path or a file name says nothing Dagger does not.
func DaggerModuleDirs(ctx context.Context, src *core.Directory) ([]string, error) {
	return daggerModuleDirsIn(ctx, directory.Tree{Directory: src})
}

// daggerModuleDirsIn returns the directories of the workspace's own Dagger
// modules as the dagger.toml of source lists them, as DaggerModuleDirs does.
func daggerModuleDirsIn(ctx context.Context, source tree.Tree) ([]string, error) {
	ok, err := source.Exists(ctx, declaration.Config)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", declaration.Config, err)
	}

	if !ok {
		return nil, nil
	}

	contents, err := source.Contents(ctx, declaration.Config)
	if err != nil {
		return nil, err
	}

	modules, err := daggertoml.Modules(contents)
	if err != nil {
		return nil, err
	}

	return slices.Sorted(maps.Values(modules)), nil
}
