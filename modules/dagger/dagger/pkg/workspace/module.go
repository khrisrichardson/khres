// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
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
	ok, err := source.Exists(ctx, Config)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", Config, err)
	}

	if !ok {
		return nil, nil
	}

	contents, err := source.Contents(ctx, Config)
	if err != nil {
		return nil, err
	}

	modules, err := daggertoml.Modules(contents)
	if err != nil {
		return nil, err
	}

	return slices.Sorted(maps.Values(modules)), nil
}

// DaggerModuleHome returns the directory a module's source stands for: the
// source itself, or, for a module whose code sits in a .dagger directory beside
// what it builds, as a KRM function's does, the directory that holds it. A
// module is named, and its README names it, by that directory.
func DaggerModuleHome(source string) string {
	return strings.TrimSuffix(source, "/.dagger")
}

// DaggerModuleDir returns the directory of the calling module in the workspace,
// such as modules/o/r/cmd/tool, so a module never spells its own path.
func DaggerModuleDir(ctx context.Context) (string, error) {
	dir, err := core.NewCurrentModule().SourceSubpath(ctx)
	if err != nil {
		return "", fmt.Errorf("locate module: %w", err)
	}

	return dir, nil
}

// WithDaggerModuleFile returns the change that writes file as name in the
// calling module's directory, the way a module's generator writes its own
// generated file, such as commands.gen.go. It reads nothing of the workspace
// but that file, which f must declare an output in its module.
func (f Files) WithDaggerModuleFile(
	ctx context.Context,
	ws *core.Workspace,
	name string,
	file *core.File,
) (*core.Changeset, error) {
	if !f.writesInModule(name) {
		return nil, fmt.Errorf("%s is no output its Files declares in its module", name)
	}

	dir, err := DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	target := path.Join(dir, name)
	base := ws.Directory("/", core.WorkspaceDirectoryOpts{Include: []string{target}})

	return base.WithFile(target, file).Changes(base), nil
}

// WithDaggerModuleDirectory returns the change that writes the files of dir
// into the calling module's directory, keeping the files dir does not hold, the
// way a module's generator writes several of its own files, such as an npm
// lock. It reads nothing of the workspace but the module's directory, and each
// file of dir must be an output f declares in its module.
func (f Files) WithDaggerModuleDirectory(
	ctx context.Context,
	ws *core.Workspace,
	dir *core.Directory,
) (*core.Changeset, error) {
	entries, err := dir.Glob(ctx, "**")
	if err != nil {
		return nil, err
	}

	for _, e := range entries {
		if !strings.HasSuffix(e, "/") && !f.writesInModule(e) {
			return nil, fmt.Errorf("%s is no output its Files declares in its module", e)
		}
	}

	module, err := DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	base := ws.Directory("/", core.WorkspaceDirectoryOpts{Include: []string{module + "/**"}})

	return base.WithDirectory(module, dir).Changes(base), nil
}
