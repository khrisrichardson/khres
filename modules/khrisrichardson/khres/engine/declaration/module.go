// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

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

// HoldsDaggerModule reports whether ws holds the calling module's own directory.
// It doesn't when the module is loaded from another repository: the module's
// generated files, its pins and its lock are that repository's to keep, so a
// generator of those has nothing to write in ws.
func (Files) HoldsDaggerModule(ctx context.Context, ws *core.Workspace) (bool, error) {
	dir, err := DaggerModuleDir(ctx)
	if err != nil {
		return false, err
	}

	include := make([]string, 0, len(model.Manifests))
	for _, name := range model.Manifests {
		include = append(include, path.Join(dir, name))
	}

	found, err := ws.Directory("/", core.WorkspaceDirectoryOpts{Include: include}).Glob(ctx, "**")
	if err != nil {
		return false, fmt.Errorf("look for the module in the workspace: %w", err)
	}

	return slices.ContainsFunc(include, func(manifest string) bool {
		return slices.Contains(found, manifest)
	}), nil
}

// WithDaggerModuleFile returns the change that writes file as name in the
// calling module's directory, the way a module's generator writes its own
// generated file, such as commands.gen.go. It reads nothing of the workspace
// but that file, which f must declare an output in its module, and whether the
// workspace holds the module: when it doesn't, the change is empty.
func (f Files) WithDaggerModuleFile(
	ctx context.Context,
	ws *core.Workspace,
	name string,
	file *core.File,
) (*core.Changeset, error) {
	if !model.Files(f).WritesInModule(name) {
		return nil, fmt.Errorf("%s is no output its Files declares in its module", name)
	}

	if held, err := f.HoldsDaggerModule(ctx, ws); err != nil || !held {
		return unchanged(), err
	}

	dir, err := DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	base := under(ws, dir, core.WorkspaceDirectoryOpts{Include: []string{name}})

	return base.WithFile(path.Join(dir, name), file).Changes(base), nil
}

// WithDaggerModuleDirectory returns the change that writes the files of dir
// into the calling module's directory, keeping the files dir does not hold, the
// way a module's generator writes several of its own files, such as an npm
// lock. It reads nothing of the workspace but the module's directory, and each
// file of dir must be an output f declares in its module. When the workspace
// doesn't hold the module, the change is empty.
func (f Files) WithDaggerModuleDirectory(
	ctx context.Context,
	ws *core.Workspace,
	dir *core.Directory,
) (*core.Changeset, error) {
	if held, err := f.HoldsDaggerModule(ctx, ws); err != nil || !held {
		return unchanged(), err
	}

	entries, err := dir.Glob(ctx, "**")
	if err != nil {
		return nil, err
	}

	for _, e := range entries {
		if !strings.HasSuffix(e, "/") && !model.Files(f).WritesInModule(e) {
			return nil, fmt.Errorf("%s is no output its Files declares in its module", e)
		}
	}

	module, err := DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	base := under(ws, module, core.WorkspaceDirectoryOpts{})

	return base.WithDirectory(module, dir).Changes(base), nil
}

// under returns a directory that holds the workspace's dir, at its own path, and
// nothing else. It names dir by its path, which a pattern would take a bracket of
// for more than it is.
func under(ws *core.Workspace, dir string, opts core.WorkspaceDirectoryOpts) *core.Directory {
	return core.NewDirectory().WithDirectory(dir, ws.Directory("/"+dir, opts))
}

// unchanged returns the change that writes nothing.
func unchanged() *core.Changeset {
	empty := core.NewDirectory()

	return empty.Changes(empty)
}
