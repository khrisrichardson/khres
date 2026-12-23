// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The SARIF golangci-lint writes for a run with nothing found, and for one
// with an issue, as its printer writes them.
const (
	noIssues = `{"version":"2.1.0","$schema":"https://json.schemastore.org/sarif-2.1.0.json",` +
		`"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[]}]}`
	anIssue = `{"version":"2.1.0","$schema":"https://json.schemastore.org/sarif-2.1.0.json",` +
		`"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[{"ruleId":"errcheck",` +
		`"level":"error","message":{"text":"unchecked error"},"locations":[{"physicalLocation":` +
		`{"artifactLocation":{"uri":"a.go","index":0},"region":{"startLine":3,"startColumn":2}}}]}]}]}`
)

// A run is clean only when golangci-lint exits 0 over some package with
// nothing found; an issue with status 1 is findings, kept as golangci-lint
// states it; and every other ending could not run.
func TestJudge(t *testing.T) {
	packages := []string{"example.com/m", "example.com/m/sub"}

	for _, c := range []struct {
		name     string
		code     int
		report   string
		packages []string
		want     outcome.Outcome
	}{
		{"clean", 0, noIssues, packages, outcome.Clean},
		{"an issue", issuesFound, anIssue, packages, outcome.Findings},
		{"failure", 3, noIssues, packages, outcome.CouldNotRun},
		{"no Go files", noGoFiles, noIssues, packages, outcome.CouldNotRun},
		{"status 1 with nothing found", issuesFound, noIssues, packages, outcome.CouldNotRun},
		{"status 0 with an issue", 0, anIssue, packages, outcome.CouldNotRun},
		{"unreadable report", 0, "not sarif", packages, outcome.CouldNotRun},
		{"no run in the report", 0, `{"version":"2.1.0","runs":[]}`, packages, outcome.CouldNotRun},
		{"a run with no results", 0, `{"version":"2.1.0","runs":[{}]}`, packages, outcome.CouldNotRun},
		{"nothing examined", 0, noIssues, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("golangci-lint", "2.16.0")
			if err := judge(run, c.code, c.report, "boom", c.packages); err != nil {
				outcome.Failed(run, err)
			}

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}
		})
	}

	run := outcome.NewRun("golangci-lint", "2.16.0")
	if err := judge(run, issuesFound, anIssue, "", packages); err != nil {
		t.Fatal(err)
	}

	r := run.Results[0]
	if *r.RuleID != "errcheck" || len(run.Artifacts) != len(packages) {
		t.Errorf("result rule %q over %d artifacts, want errcheck over %d",
			*r.RuleID, len(run.Artifacts), len(packages))
	}
}
