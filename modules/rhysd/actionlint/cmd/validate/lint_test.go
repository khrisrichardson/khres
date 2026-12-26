// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	_ "embed"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// problems is what the pinned actionlint printed, with -format '{{json .}}',
// for a workflow with a pull request's title in a script, on line 6, and an
// undefined property of matrix, on line 7.
//
//go:embed testdata/problems.json
var problems string

// A run is findings only when actionlint's status and its JSON agree that it
// found something, clean only when they agree that it did not, and could not
// run whenever they disagree or either says it failed.
func TestJudge(t *testing.T) {
	// nothing is what it prints when it finds no problem.
	const nothing = "[]\n"

	files := []string{".github/", ".github/workflows/", ".github/workflows/bad.yaml"}

	for name, tc := range map[string]struct {
		code   int
		report string
		files  []string
		want   outcome.Outcome
	}{
		"clean":                      {0, nothing, files, outcome.Clean},
		"problems":                   {problemsFound, problems, files, outcome.Findings},
		"nothing examined":           {0, nothing, files[:2], outcome.CouldNotRun},
		"problems and status 0":      {0, problems, files, outcome.CouldNotRun},
		"status 1 and no problem":    {problemsFound, nothing, files, outcome.CouldNotRun},
		"status 1 and no report":     {problemsFound, "", files, outcome.CouldNotRun},
		"no report":                  {0, "", files, outcome.CouldNotRun},
		"a null report":              {0, "null\n", files, outcome.CouldNotRun},
		"a report that is an object": {0, "{}\n", files, outcome.CouldNotRun},
		"an invalid option":          {2, "", files, outcome.CouldNotRun},
		"a fatal error":              {3, problems, files, outcome.CouldNotRun},
	} {
		run := outcome.NewRun("actionlint", "1.7.12")
		if err := judge(run, tc.code, tc.report, "", tc.files, nil); err != nil {
			outcome.Failed(run, err)
		}

		if got := outcome.Of(run); got != tc.want {
			t.Errorf("%s: %s, want %s: %v", name, got, tc.want, outcome.Err(run))
		}
	}
}

// Each problem is a result under its kind, at its file, line and column.
func TestJudgeResults(t *testing.T) {
	const file = ".github/workflows/bad.yaml"

	run := outcome.NewRun("actionlint", "1.7.12")
	if err := judge(run, problemsFound, problems, "", []string{file}, nil); err != nil {
		t.Fatal(err)
	}

	want := [][2]int{{6, 26}, {7, 21}}
	if len(run.Results) != len(want) {
		t.Fatalf("%d results, want %d", len(run.Results), len(want))
	}

	for i, r := range run.Results {
		at := r.Locations[0].PhysicalLocation
		if *r.RuleID != "expression" || *at.ArtifactLocation.URI != file ||
			*at.Region.StartLine != want[i][0] || *at.Region.StartColumn != want[i][1] {
			t.Errorf("result %d is %s at %s:%d:%d, want expression at %s:%d:%d", i, *r.RuleID,
				*at.ArtifactLocation.URI, *at.Region.StartLine, *at.Region.StartColumn,
				file, want[i][0], want[i][1])
		}
	}
}

// Each problem is placed where place says it is, when it says so.
func TestJudgePlaces(t *testing.T) {
	const file = "action.yml"

	run := outcome.NewRun("actionlint", "1.7.12")

	err := judge(run, problemsFound, problems, "", []string{file}, func(p problem) problem {
		p.Path, p.Line, p.Column = file, p.Line+1, p.Column+2

		return p
	})
	if err != nil {
		t.Fatal(err)
	}

	at := run.Results[0].Locations[0].PhysicalLocation
	if *at.ArtifactLocation.URI != file || *at.Region.StartLine != 7 || *at.Region.StartColumn != 28 {
		t.Errorf("the first problem is at %s:%d:%d, want %s:7:28", *at.ArtifactLocation.URI,
			*at.Region.StartLine, *at.Region.StartColumn, file)
	}
}
