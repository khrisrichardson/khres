// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// A finding is what a check found, at a line of a file of the workspace, or at
// the file when line is 0.
type finding struct {
	file    string
	line    int
	message string
}

// keep records the receipt of check, which receipt returns, and returns how it
// ended as an error.
func keep(ctx context.Context, check string, fill func(run *sarif.Run) error) error {
	run := receipt(ctx, check, fill)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// receipt returns the receipt of check, which judges by this module's own code:
// fill fills the run, and its error is why it could not run.
func receipt(ctx context.Context, check string, fill func(run *sarif.Run) error) *sarif.Run {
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

	return run
}

// judge fills run with found, what a check found, a result of rule each, at its
// file and line.
func judge(run *sarif.Run, rule string, found []finding) {
	run.Results = []*sarif.Result{}

	for _, f := range found {
		location := sarif.NewPhysicalLocation().
			WithArtifactLocation(sarif.NewSimpleArtifactLocation(f.file))
		if f.line > 0 {
			location = location.WithRegion(sarif.NewRegion().WithStartLine(f.line))
		}

		run.Results = append(run.Results, sarif.NewRuleResult(rule).
			WithMessage(sarif.NewTextMessage(f.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(location)}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}
