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

// A finding is what a check found by rule, at uri: a path of the workspace,
// or a Dagger function's link.
type finding struct {
	uri, rule, message string
}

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

// judge fills run with examined, what a check read or ran, and found, a result
// each, at its uri.
func judge(run *sarif.Run, examined []string, found []finding) {
	run.Results = []*sarif.Result{}

	for _, e := range examined {
		run.AddDistinctArtifact(e)
	}

	for _, f := range found {
		run.Results = append(run.Results, sarif.NewRuleResult(f.rule).
			WithMessage(sarif.NewTextMessage(f.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(f.uri)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// link returns the DAG link of function of the Dagger object typ, as Dagger
// names it: dag://#Shfmt.withFile.
func link(typ, function string) string {
	return "dag://#" + typ + "." + function
}
