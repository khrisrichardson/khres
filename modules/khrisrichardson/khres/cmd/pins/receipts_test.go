// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// projectPath is the project the tests examine.
const projectPath = "modules/o/r"

// What a check read or ran is what it examined; each finding is a result of
// its rule at its uri; a check that examined nothing could not run.
func TestJudge(t *testing.T) {
	missing := finding{uri: projectPath, rule: "readme-missing", message: "no README.md"}

	for _, c := range []struct {
		name     string
		examined []string
		found    []finding
		want     outcome.Outcome
	}{
		{"clean", []string{projectPath}, nil, outcome.Clean},
		{"a finding", []string{projectPath}, []finding{missing}, outcome.Findings},
		{"nothing examined", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("transform receipt", "v0.0.0")
			outcome.Reported(run, outcome.KindDirectory, c.examined...)
			judge(run, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Results) != len(c.found) {
				t.Fatalf("results = %d, want %d", len(run.Results), len(c.found))
			}

			for i, r := range run.Results {
				uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI
				if *r.RuleID != c.found[i].rule || uri != c.found[i].uri {
					t.Errorf("result %d = %s at %s, want %+v", i, *r.RuleID, uri, c.found[i])
				}
			}
		})
	}
}
