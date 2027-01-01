// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/reconcile/internal/dagger"
	"dagger/reconcile/paths"
)

// pathsFiles is what Paths reads.
var pathsFiles = paths.Files

// Paths fails when a generator or a check names a path that is not there.
//
// Each generator and check declares what it reads in a declaration.Files. A
// literal path among it, a file or a directory, not a glob or a stand-in,
// that is not in the workspace reads nothing, so a move or a rename that
// leaves one behind fails the change that makes it, naming the function and
// the path, rather than leaving a reader that examines nothing until it runs.
// A function dagger.toml skips is not held to it, since Dagger does not list
// it, nor is one of a module pinned from another repository, which holds it to
// the paths of its own. Its receipt examines each literal path the declarations name, and finds
// each that is not there, at the path.
// +check
func (*Reconcile) Paths(ctx context.Context, ws *dagger.Workspace) error {
	source := pathsFiles.Source(ws)
	artifacts := pathsFiles.Artifacts(ws)

	return keep(ctx, paths.Check.Name, func(run *sarif.Run) error {
		declared, err := directory.Generators(ctx, source, artifacts)
		if err != nil {
			return err
		}

		checks, err := directory.Checks(ctx, source, artifacts)
		if err != nil {
			return err
		}

		maps.Copy(declared, checks)

		workspace := treedirectory.Tree{Directory: source}

		own, err := paths.Own(ctx, workspace, declared)
		if err != nil {
			return err
		}

		judgment, directories, err := paths.Judge(ctx, workspace, own)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindDirectory, directories...)
		judgment.Record(run)

		return nil
	})
}
