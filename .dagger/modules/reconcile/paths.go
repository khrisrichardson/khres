// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/reconcile/internal/dagger"
)

// pathsFiles is what Paths reads: every file, since a declaration may name
// any, and the modules, whose generators and checks Dagger finds.
var pathsFiles = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Paths fails when a generator or a check names a path that is not there.
//
// Each generator and check declares what it reads in a declaration.Files. A
// literal path among it, a file or a directory, not a glob or a stand-in,
// that is not in the workspace reads nothing, so a move or a rename that
// leaves one behind fails the change that makes it, naming the function and
// the path, rather than leaving a reader that examines nothing until it runs.
// A function dagger.toml skips is not held to it, since Dagger does not list
// it. Its receipt examines each literal path the declarations name, and finds
// each that is not there, at the path.
// +check
func (*Reconcile) Paths(ctx context.Context, ws *dagger.Workspace) error {
	source := pathsFiles.Source(ws)
	artifacts := pathsFiles.Artifacts(ws)

	return keep(ctx, "reconcile paths", func(run *sarif.Run) error {
		declared, err := directory.Generators(ctx, source, artifacts)
		if err != nil {
			return err
		}

		checks, err := directory.Checks(ctx, source, artifacts)
		if err != nil {
			return err
		}

		maps.Copy(declared, checks)

		named, missing, err := discovery.Unmatched(ctx, treedirectory.Tree{Directory: source}, declared)
		if err != nil {
			return err
		}

		judge(run, named, gone(missing))

		return nil
	})
}

// gone returns each missing path as a finding at the path.
func gone(missing []discovery.MissingPathError) []finding {
	found := make([]finding, 0, len(missing))
	for _, m := range missing {
		found = append(found, finding{m.Path, "path-not-there", m.Error()})
	}

	return found
}
