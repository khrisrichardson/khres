// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"os"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile/workspace"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

// againControls returns the controls of what a reconcile makes of one generator: of a file that
// it writes otherwise, and of a run on what it wrote.
func againControls() []control.Control {
	const generator = "first"

	// writing returns a reconcile of a workspace whose one generator writes contents, an
	// expression in Dang, to the planted file, which has had. It finds the files that the
	// reconcile changes.
	writing := func(had, contents string) func(context.Context) error {
		dir := planted{
			functions: "  pub " + generator + "(source: Directory! @defaultPath(path: \"/\")): " +
				"Changeset! @generate {\n    source.withNewFile(\"" + plantedFile + "\", " + contents +
				").changes(source)\n  }\n",
			files: writes(generator, plantedFile),
			more:  map[string]string{plantedFile: had},
		}.directory()

		return func(ctx context.Context) error {
			return keep(ctx, "reconcile reconciled", func(run *sarif.Run) error {
				found, err := workspace.Reconcile(ctx, dir.AsWorkspace(), core.NewChangeset(),
					reconcile.Options{All: true, Log: os.Stderr})
				if err != nil {
					return err
				}

				return record(ctx, run, []string{plantedFile}, found)
			})
		}
	}

	controls := []control.Control{
		{
			Input: "a generator that adds a line to its own file",
			Want:  outcome.CouldNotRun,
			Says:  "planted/" + generator + " changes its own output when it runs again: " + plantedFile,
			Run:   writing("", "source.file(\""+plantedFile+"\").contents + \"a line\\n\""),
		},
		{
			Input: "a file that is not what its generator writes",
			Want:  outcome.Findings, At: plantedFile, Says: outOfDate,
			Run: writing("another line\n", "\"a line\\n\""),
		},
		{
			Input: "a file that is what its generator writes",
			Want:  outcome.Clean, At: plantedFile, Run: writing("a line\n", "\"a line\\n\""),
		},
	}

	for i := range controls {
		controls[i].Check = reconciledCall
	}

	return controls
}
