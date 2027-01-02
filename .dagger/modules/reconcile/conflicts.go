// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/reconcile/conflicts"
	"dagger/reconcile/internal/dagger"
)

// conflictsFiles is what Conflicts reads.
var conflictsFiles = conflicts.Files

// Conflicts fails when two generators own the same of a file.
//
// Each generator declares the files it writes in a declaration.Files, read from
// its module's source, and, of a file it shares with others, the part it
// owns. One that writes a file whole leaves none of it to another, and two
// that share a file own different parts of it, but for a normalizer's output
// or a Cleanup, which yield to every other. Conflicts holds the declarations to
// that as the files stand, so the files generators settle on do not depend
// on which of them ran last. It reads the declarations with every package
// that registers a kind of part or a stand-in imported, as the registrations
// this module imports name them. Its receipt examines each file a generator
// claims, or dagger.toml where none claims any, and finds each conflict, at its
// file.
// +check
func (*Reconcile) Conflicts(ctx context.Context, ws *dagger.Workspace) error {
	source := conflictsFiles.Source(ws)
	artifacts := conflictsFiles.Artifacts(ws)

	return keep(ctx, conflicts.Check.Name, func(run *sarif.Run) error {
		generators, err := directory.Generators(ctx, source, artifacts)
		if err != nil {
			return err
		}

		judgment, err := conflicts.Judge(ctx, treedirectory.Tree{Directory: source}, generators)
		if err != nil {
			return err
		}

		judgment.Record(run)

		return nil
	})
}
