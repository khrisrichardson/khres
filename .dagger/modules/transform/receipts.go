// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

// A finding is what a check found by rule, at uri, a path of the workspace.
type finding struct {
	uri, rule, message string
}

// judge fills run with found, what a check found, a result each, at its uri.
func judge(run *sarif.Run, found []finding) {
	run.Results = []*sarif.Result{}

	for _, f := range found {
		run.Results = append(run.Results, sarif.NewRuleResult(f.rule).
			WithMessage(sarif.NewTextMessage(f.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(f.uri)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}
