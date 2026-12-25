// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"io/fs"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/generate/flags"
	"dagger/generate/internal/dagger"
)

// flagsFiles is what Flags reads and writes.
var flagsFiles = flags.Files

// Flags writes the flags Dagger's CLI has taken for its own.
//
// dagger call makes a flag of each argument of a function, and stops at one
// whose name the CLI already has. The names come from the CLI's own command
// tree, by a program built with the source of the release the workspace's
// modules target, since the CLI lists only the flags it does not hide, and a
// hidden one is taken too. The package it writes them to is where a check and a
// generator read them, so neither keeps a list of its own. Its stale check
// fails when the release's CLI has other flags than the file lists.
// +generate
func (*Generate) Flags(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, flagsFiles, &cs, &err)

	src := flagsFiles.Source(ws)

	runner, err := goRunner(ctx)
	if err != nil {
		return nil, err
	}

	var source *treedirectory.Files

	defer func() {
		if source != nil {
			err = errors.Join(err, source.Close())
		}
	}()

	return edited(ctx, flags.Generator(
		func(ctx context.Context, release string, program tree.Edit) (fs.FS, error) {
			source = treedirectory.NewFiles(ctx, core.Git(flags.Repository).Tag(release).Tree().
				WithNewFile(program.Path, program.Contents))

			return source, nil
		}), src, runner)
}
