// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/validate/internal/dagger"
)

// keep returns the error of the receipt of check, which judges by this
// module's own code: fill fills the run, and its error is why it could not run.
func keep(ctx context.Context, check string, fill func(run *sarif.Run) error) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun(check, version)

	if err == nil {
		err = fill(run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// judge fills run with found, what a check found, a result each, at its uri.
func judge(run *sarif.Run, found []checks.Finding) {
	(&checks.Judgment{Found: found}).Record(run)
}

// verdict returns the error of the receipt of check's judgment of src, the files it
// declares.
func verdict(ctx context.Context, check *checks.Check, src *dagger.Directory) error {
	return keep(ctx, check.Name, func(run *sarif.Run) error {
		judgment, err := check.JudgeIn(ctx, checks.Place{
			Tree: treedirectory.Tree{Directory: src},
		})
		if err != nil {
			return err
		}

		judgment.Record(run)

		return nil
	})
}

// link returns the DAG link of function of the Dagger object typ, as Dagger
// names it: dag://#Shfmt.withFile.
func link(typ, function string) string {
	return "dag://#" + typ + "." + function
}
