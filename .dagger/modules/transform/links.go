// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/function"
	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// moduleDirs returns the source directory of each of the workspace's own
// modules, by name, as dagger.toml records them, read once. A module from
// outside the workspace, such as an SDK's, has none.
func (t *tables) moduleDirs(ctx context.Context) (map[string]string, error) {
	return t.dirs.get(func() (map[string]string, error) { return t.readModuleDirs(ctx) })
}

// readModuleDirs reads what moduleDirs returns.
func (t *tables) readModuleDirs(ctx context.Context) (map[string]string, error) {
	contents, err := t.source.File("dagger.toml").Contents(ctx)
	if err != nil {
		return nil, err
	}

	return daggertoml.Modules(contents)
}

// linked returns text, a Markdown code span, linked from a README in dir to
// where the function name is declared, or as it is when that is not found.
func (t *tables) linked(ctx context.Context, dir, text, name string) (string, error) {
	declarations, err := t.declarations.get(func() (*function.Declarations, error) {
		dirs, err := t.moduleDirs(ctx)

		return function.NewDeclarations(treedirectory.Tree{Directory: t.source}, dirs), err
	})
	if err != nil {
		return "", err
	}

	d, ok, err := declarations.Of(ctx, name)
	if err != nil || !ok {
		return text, err
	}

	return mdtable.Link(dir, text, d.File, d.Line)
}

// moduleLink returns text linked from a README in dir to the directory of the
// module name, or as it is when the module is not the workspace's own.
func (t *tables) moduleLink(ctx context.Context, dir, text, name string) (string, error) {
	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return "", err
	}

	module, ok := dirs[name]
	if !ok {
		return text, nil
	}

	return mdtable.Link(dir, text, module, 0)
}
