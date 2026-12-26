// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	_ "embed"
	"encoding/json"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// bad is the file the reports are of.
const bad = "bad.md"

// What lint.mjs printed with markdownlint-cli2 0.25.0 and its SARIF formatter
// 0.0.5.
var (
	// problems is for a file with a broken relative link, on line 3, and fenced
	// code without a language, on line 5.
	//
	//go:embed testdata/problems.sarif
	problems string
	// warned is for a file whose one problem is of a rule its configuration
	// makes a warning.
	//
	//go:embed testdata/warning.sarif
	warned string
	// nothing is for a file with no problem.
	//
	//go:embed testdata/clean.sarif
	nothing string
)

// A run is findings only when markdownlint-cli2's status and its SARIF agree
// that it found an error, clean only when they agree that it did not, and could
// not run whenever they disagree or either says it failed.
func TestJudge(t *testing.T) {
	files := []string{bad}

	for name, tc := range map[string]struct {
		code   int
		report string
		files  []string
		want   outcome.Outcome
	}{
		"clean":                    {0, nothing, files, outcome.Clean},
		"a warning":                {0, warned, files, outcome.Clean},
		"problems":                 {problemsFound, problems, files, outcome.Findings},
		"nothing examined":         {0, nothing, nil, outcome.CouldNotRun},
		"problems and status 0":    {0, problems, files, outcome.CouldNotRun},
		"status 1 and no problem":  {problemsFound, nothing, files, outcome.CouldNotRun},
		"status 1 and a warning":   {problemsFound, warned, files, outcome.CouldNotRun},
		"no report":                {0, "", files, outcome.CouldNotRun},
		"a report with no run":     {0, `{"version":"2.1.0","runs":[]}`, files, outcome.CouldNotRun},
		"a run with no results":    {0, `{"version":"2.1.0","runs":[{}]}`, files, outcome.CouldNotRun},
		"a failure":                {2, "", files, outcome.CouldNotRun},
		"a failure after problems": {2, problems, files, outcome.CouldNotRun},
	} {
		run := outcome.NewRun("markdownlint-cli2", "0.25.0")
		if err := judge(run, tc.code, tc.report, "", tc.files); err != nil {
			outcome.Failed(run, err)
		}

		if got := outcome.Of(run); got != tc.want {
			t.Errorf("%s: %s, want %s: %v", name, got, tc.want, outcome.Err(run))
		}
	}
}

// Each problem is a result under its rule, at its file and line, that states
// nothing markdownlint-cli2 did not.
func TestJudgeResults(t *testing.T) {
	run := outcome.NewRun("markdownlint-cli2", "0.25.0")
	if err := judge(run, problemsFound, problems, "", []string{bad}); err != nil {
		t.Fatal(err)
	}

	want := []struct {
		rule string
		line int
	}{{"relative-links", 3}, {"MD040", 5}}
	if len(run.Results) != len(want) {
		t.Fatalf("%d results, want %d", len(run.Results), len(want))
	}

	for i, r := range run.Results {
		at := r.Locations[0].PhysicalLocation
		if *r.RuleID != want[i].rule || r.Level != "error" ||
			*at.ArtifactLocation.URI != bad || *at.Region.StartLine != want[i].line {
			t.Errorf("result %d is %s %s at %s:%d, want error %s at bad.md:%d", i, r.Level,
				*r.RuleID, *at.ArtifactLocation.URI, *at.Region.StartLine, want[i].rule, want[i].line)
		}

		stated, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}

		// Each is 0 when go-sarif reads a log that leaves it out.
		for _, unstated := range []string{
			`"byteOffset":0`, `"charOffset":0`, `"rank":0`, `"ruleIndex":0`,
		} {
			if strings.Contains(string(stated), unstated) {
				t.Errorf("result %d states %s: %s", i, unstated, stated)
			}
		}
	}
}
