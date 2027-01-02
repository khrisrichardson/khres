// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/reconcile/internal/dagger"
	"dagger/reconcile/paths"
)

// pathsFiles is what Paths reads.
var pathsFiles = paths.Files

// Paths fails when what a generator or a check declares is not there, or not all it is given.
//
// Each generator and check declares what it reads in a declaration.Files. A
// literal path among it, a file or a directory, not a glob or a stand-in,
// that is not in the workspace reads nothing, so a move or a rename that
// leaves one behind fails the change that makes it, naming the function and
// the path, rather than leaving a reader that examines nothing until it runs.
// A declarations.yaml that names no generator or check of its module is found too, at the file:
// the function that the name was meant for is then taken to declare nothing. So is a function
// that Dagger gives a file its declaration leaves out, as the default path of an argument, at
// that file: a change to it would not run the function.
//
// A function dagger.toml skips is not held to its paths, since Dagger does not list
// it, nor is one of a module pinned from another repository, which holds it to
// the paths of its own. What a module's constructor is given is not judged, since not every
// function reads it. Its receipt examines each literal path the declarations name, each file the
// functions are given and each declarations.yaml, or dagger.toml where there is none of these, and
// finds each that is not as it must be. It notes each check that a declarations.yaml beside its
// module leaves out, which every change runs.
// +check
func (*Reconcile) Paths(ctx context.Context, ws *dagger.Workspace) error {
	source := pathsFiles.Source(ws)
	artifacts := pathsFiles.Artifacts(ws)
	configured := pathsFiles.Workspace(ws)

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

		skipped, err := skip.Skipped(ctx, configured)
		if err != nil {
			return err
		}

		names := slices.Collect(maps.Keys(declared))
		for _, f := range skipped {
			names = append(names, f.Module+"/"+f.Name)
		}

		files, misnamed, err := declarations.DataFiles(ctx, workspace, names)
		if err != nil {
			return err
		}

		own, err := paths.Own(ctx, workspace, declared)
		if err != nil {
			return err
		}

		judgment, directories, err := paths.Judge(ctx, workspace, own)
		if err != nil {
			return err
		}

		paths.AddNames(judgment, files, misnamed)

		undeclared, err := paths.Undeclared(ctx, workspace, own, files)
		if err != nil {
			return err
		}

		given, err := directory.GivenOf(ctx, source, artifacts)
		if err != nil {
			return err
		}

		err = paths.AddGiven(ctx, judgment, workspace, own, given)
		if err != nil {
			return err
		}

		paths.AddConfig(judgment, directories)
		outcome.Reported(run, outcome.KindDirectory, directories...)
		judgment.Record(run)

		for _, text := range undeclared {
			run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
				WithDescriptor(sarif.NewReportingDescriptorReference().WithID("undeclared")).
				WithMessage(sarif.NewTextMessage(text)))
		}

		return nil
	})
}
