// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"os"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile/workspace"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

// againControls returns the controls of what a reconcile makes of a generator that runs
// again on what it wrote.
func againControls() []control.Control {
	const generator = "first"

	// writing returns a reconcile of a workspace whose one generator writes contents, an
	// expression in Dang, to the planted file.
	writing := func(contents string) func(context.Context) error {
		dir := planted{
			functions: "  pub " + generator + "(source: Directory! @defaultPath(path: \"/\")): " +
				"Changeset! @generate {\n    source.withNewFile(\"" + plantedFile + "\", " + contents +
				").changes(source)\n  }\n",
			files: writes(generator, plantedFile),
		}.directory()

		return func(ctx context.Context) error {
			return keep(ctx, "reconcile reconciled", func(run *sarif.Run) error {
				_, err := workspace.Reconcile(ctx, dir.AsWorkspace(), core.NewChangeset(),
					reconcile.Options{All: true, Log: os.Stderr})
				if err != nil {
					return err
				}

				judgment := checks.Judgment{Kind: outcome.KindFile, Examined: []string{plantedFile}}
				judgment.Record(run)

				return nil
			})
		}
	}

	controls := []control.Control{
		{
			Input: "a generator that adds a line to its own file",
			Want:  outcome.CouldNotRun,
			Says:  "planted/" + generator + " changes its own output when it runs again: " + plantedFile,
			Run:   writing("source.file(\"" + plantedFile + "\").contents + \"a line\\n\""),
		},
		{
			Input: "a generator that writes its file once",
			Want:  outcome.Clean, At: plantedFile, Run: writing("\"a line\\n\""),
		},
	}

	for i := range controls {
		controls[i].Check = reconciledCall
	}

	return controls
}
