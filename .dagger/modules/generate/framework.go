// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger.io/dagger/core"

	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
	"dagger/generate/tools"
)

// Framework returns the framework the CLI of the tool module at module in
// source reads its commands with, as Tool finds it: cobra, kingpin or flag.
//
// It reads what the CLI's own packages import at the version the module's
// env.yaml pins, and not the framework its record names, for a check to compare
// the two. It fails for an npm CLI, which is not Go.
func (*Generate) Framework(
	ctx context.Context,
	// The workspace's files, of which it reads the module's tool.yaml and
	// env.yaml.
	source *dagger.Directory,
	// The tool module's directory in source.
	module string,
) (string, error) {
	file := path.Join(module, record.File)

	r, err := tools.ReadRecord(ctx, treedirectory.Tree{Directory: source}, file)
	if err != nil {
		return "", err
	}

	if r.Install.Npm != nil {
		return "", fmt.Errorf("%s installs an npm CLI, which has no Go framework", file)
	}

	t, _, err := pinnedTool(ctx, source, r, file)
	if err != nil {
		return "", err
	}

	imports, err := ownImports(ctx, pinnedTree(t), r.CLI.Pkg, ".")
	if err != nil {
		return "", err
	}

	framework, err := record.FrameworkOf(imports)
	if err != nil {
		return "", fmt.Errorf("%s: %w", r.CLI.Pkg, err)
	}

	return framework, nil
}

// pinnedTree returns the tree of t's repository at the release its pin names:
// the commit of a build from source, whose pin has one, or the release's tag.
func pinnedTree(t *tools.Tool) *core.Directory {
	repo := core.Git(t.Repo)
	if t.Commit != "" {
		return repo.Commit(t.Commit).Tree()
	}

	return repo.Tag(t.Ref).Tree()
}

// discoverFramework returns the framework t's CLI reads its commands with,
// from what its own packages, those of its repository's modules, import at the
// pinned commit.
func discoverFramework(ctx context.Context, t *tools.Tool) (string, error) {
	imports, err := ownImports(ctx, pinnedTree(t), t.Module, t.Pkg)
	if err != nil {
		return "", err
	}

	framework, err := record.FrameworkOf(imports)
	if err != nil {
		return "", fmt.Errorf("%s: %w: pass the framework", t.Pkg, err)
	}

	return framework, nil
}

// ownImports returns what the own packages of the command pkg import, listed
// from the directory dir of tree.
func ownImports(ctx context.Context, tree *core.Directory, dir, pkg string) ([]string, error) {
	command := path.Join(dir, pkg)

	out, err := gotool.New(gotool.GolangOpts{Source: tree}).
		WithWorkDir(path.Clean(dir)).
		WithEnv("GOWORK", "off").
		List().
		WithExec([]string{"-deps", pkg}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the imports of %s: %w", command, err)
	}

	imports, err := golist.OwnImports(out)
	if err != nil {
		return nil, fmt.Errorf("read the imports of %s: %w", command, err)
	}

	return imports, nil
}
