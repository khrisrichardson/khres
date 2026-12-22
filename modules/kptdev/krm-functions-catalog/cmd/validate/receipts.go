// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// A finding is what a check found, at a file of the workspace.
type finding struct {
	file    string
	message string
}

// keep returns the error of the receipt of check, which runs no tool but this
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

// judge fills run with examined, the files a check read, and found, a result
// of rule each, at its file.
func judge(run *sarif.Run, rule string, examined []string, found []finding) {
	run.Results = []*sarif.Result{}

	for _, e := range examined {
		run.AddDistinctArtifact(e)
	}

	for _, f := range found {
		run.Results = append(run.Results, sarif.NewRuleResult(rule).
			WithMessage(sarif.NewTextMessage(f.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(f.file)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// pinFiles returns the files pins are in, each once, in order.
func pinFiles(pins []khrespins.Pin) []string {
	files := make([]string, 0, len(pins))
	for _, p := range pins {
		files = append(files, p.File)
	}

	slices.Sort(files)

	return slices.Compact(files)
}
