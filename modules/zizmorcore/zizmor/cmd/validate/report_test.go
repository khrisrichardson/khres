// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// none is the report of a run that found nothing.
const none = "[]"

// report returns testdata/report.json, what zizmor printed of a workflow that prints an
// issue's title: a finding with three locations, the second of which it is about.
func report(t *testing.T) string {
	t.Helper()

	contents, err := os.ReadFile("testdata/report.json")
	if err != nil {
		t.Fatal(err)
	}

	return string(contents)
}

// TestJudge checks that each finding is placed where zizmor says it is about, counted
// from 1, under the audit's name.
func TestJudge(t *testing.T) {
	run := outcome.NewRun("zizmor", "")
	if err := judge(run, 14, report(t), ""); err != nil {
		t.Fatal(err)
	}

	if len(run.Results) != 1 {
		t.Fatalf("judge found %d, want 1", len(run.Results))
	}

	got := run.Results[0]
	at := got.Locations[0].PhysicalLocation

	if *got.RuleID != "template-injection" || *at.ArtifactLocation.URI != ".github/workflows/w.yml" ||
		*at.Region.StartLine != 6 || *at.Region.StartColumn != 29 {
		t.Errorf("judge = %s at %s:%d:%d, want template-injection at .github/workflows/w.yml:6:29",
			*got.RuleID, *at.ArtifactLocation.URI, *at.Region.StartLine, *at.Region.StartColumn)
	}

	if !strings.Contains(*got.Message.Text, "attacker-controllable") {
		t.Errorf("message = %q, want what zizmor says of the place", *got.Message.Text)
	}
}

// TestJudgeCouldNotRun checks that a run zizmor did not finish, or whose status and
// report disagree, is never taken for a clean one or for findings.
func TestJudgeCouldNotRun(t *testing.T) {
	for name, tt := range map[string]struct {
		code           int
		report, stderr string
		want           string
	}{
		"failed":               {code: 1, stderr: "fatal: no audit", want: "exited 1: fatal: no audit"},
		"nothing collected":    {code: 3, report: none, want: "exited 3"},
		"unknown status":       {code: 15, report: none, want: "exited 15"},
		"no report":            {want: "read zizmor's JSON"},
		"null":                 {report: "null", want: "is null"},
		"clean with findings":  {report: report(t), want: "exited 0 with 1 findings"},
		"findings without one": {code: 14, report: none, want: "exited 14 with 0 findings"},
		"finding with no file": {code: 11, report: `[{"ident": "a"}]`, want: "names no file"},
	} {
		t.Run(name, func(t *testing.T) {
			run := outcome.NewRun("zizmor", "")

			err := judge(run, tt.code, tt.report, tt.stderr)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("judge error = %v, want it to say %q", err, tt.want)
			}
		})
	}
}

// TestJudgeClean checks that a run with no finding is clean.
func TestJudgeClean(t *testing.T) {
	run := outcome.NewRun("zizmor", "")
	if err := judge(run, 0, none, ""); err != nil {
		t.Fatal(err)
	}

	if run.Results == nil || len(run.Results) != 0 {
		t.Errorf("judge found %v, want an empty list", run.Results)
	}
}
