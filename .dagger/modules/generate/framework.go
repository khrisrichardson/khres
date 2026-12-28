// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"

	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/container"

	"dagger.io/dagger/core"

	"dagger/generate/framework"
	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
	"dagger/generate/toolchain"
	"dagger/generate/tools"
)

// Framework returns the framework the CLI of the tool module at module in
// source reads its commands with, as Tool finds it: cobra, kingpin, kong or flag.
//
// It reads what the CLI's own packages import at the version the module's
// pinned.go pins, and not the framework its record names, for a check to compare
// the two. It fails for an npm CLI, which is not Go.
func (*Generate) Framework(
	ctx context.Context,
	// The workspace's files, of which it reads the module's tool.yaml and
	// pinned.go.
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

	t, err := pinnedTool(ctx, source, r, file)
	if err != nil {
		return "", err
	}

	return find(ctx, t, r.CLI.Pkg, ".")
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
	found, err := find(ctx, t, t.Module, t.Pkg)
	if err != nil {
		return "", fmt.Errorf("%w: pass the framework", err)
	}

	return found, nil
}

// find returns the framework of the CLI whose main package is pkg, as Go names it
// from the directory dir of t's repository, at the release its pin names. Go runs
// in the golang module's container, with the caches every module shares.
func find(ctx context.Context, t *tools.Tool, dir, pkg string) (found string, err error) {
	source := treedirectory.NewFiles(ctx, pinnedTree(t))

	defer func() { err = errors.Join(err, source.Close()) }()

	runner, err := goRunner(ctx)
	if err != nil {
		return "", err
	}

	return framework.Find(ctx, runner, source, dir, pkg)
}

// goRunner returns what runs Go in the golang module's container, and no other
// tool, with that container's caches.
func goRunner(ctx context.Context) (command.Runner, error) {
	ctr := gotool.New().Ctr()
	places := map[string]string{}

	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		place, err := ctr.EnvVariable(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("find Go's %s: %w", name, err)
		}

		if place == "" {
			return nil, fmt.Errorf("the golang module's container sets no %s", name)
		}

		places[name] = place
	}

	return container.Runner{
		Container: func(_ context.Context, tool *command.Tool) (*core.Container, error) {
			if want := toolchain.Go().Module; tool.Module != want {
				return nil, fmt.Errorf("it is for %s alone, not %s", want, tool.Module)
			}

			return ctr, nil
		},
		Places: places,
	}, nil
}
