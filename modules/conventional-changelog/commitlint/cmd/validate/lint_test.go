// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	_ "embed"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// commit is where a message under test is.
const commit = "git:0123456789abcdef"

// What the pinned commitlint printed, with formatter: for a message that breaks
// no rule, one that breaks five, one that breaks a rule the configuration makes
// a warning, and one read with a configuration with no rules.
var (
	//go:embed testdata/clean.json
	clean string
	//go:embed testdata/errors.json
	failures string
	//go:embed testdata/warning.json
	warning string
	//go:embed testdata/no-rules.json
	ruleless string
)

// A run is findings only when commitlint's status and its report agree that it
// found something, clean only when they agree that it did not, and could not run
// whenever they disagree or either says it failed.
func TestJudge(t *testing.T) {
	const (
		none = `{"results":[]}`
		both = `{"results":[{"errors":[{"name":"a"}],"warnings":[{"name":"b"}]}]}`
	)

	for name, tc := range map[string]struct {
		code    int
		printed string
		want    outcome.Outcome
	}{
		"clean":                         {0, clean, outcome.Clean},
		"errors":                        {errorsExitCode, failures, outcome.Findings},
		"a warning":                     {warningsExitCode, warning, outcome.Findings},
		"an error and a warning":        {errorsExitCode, both, outcome.Findings},
		"errors and status 0":           {0, failures, outcome.CouldNotRun},
		"a warning and status 0":        {0, warning, outcome.CouldNotRun},
		"errors and the warning status": {warningsExitCode, failures, outcome.CouldNotRun},
		"a warning and the error status": {
			errorsExitCode, warning, outcome.CouldNotRun,
		},
		"nothing and the error status":   {errorsExitCode, clean, outcome.CouldNotRun},
		"nothing and the warning status": {warningsExitCode, clean, outcome.CouldNotRun},
		"no rules":                       {errorsExitCode, ruleless, outcome.CouldNotRun},
		"no report":                      {0, "", outcome.CouldNotRun},
		"a null report":                  {0, "null\n", outcome.CouldNotRun},
		"a report on no message":         {0, none, outcome.CouldNotRun},
		"a report with no list":          {0, `{"results":[{}]}`, outcome.CouldNotRun},
		"text and not a report":          {errorsExitCode, "found 1 problems", outcome.CouldNotRun},
		"a formatter that throws":        {1, "", outcome.CouldNotRun},
		"a failure with a report":        {1, failures, outcome.CouldNotRun},
		"a missing configuration":        {9, "", outcome.CouldNotRun},
	} {
		run := outcome.NewRun("commitlint", "21.3.0")
		outcome.Given(run, outcome.KindGitCommits, commit)

		if err := judge(run, tc.code, tc.printed, "", commit); err != nil {
			outcome.Failed(run, err)
		}

		if got := outcome.Of(run); got != tc.want {
			t.Errorf("%s: %s, want %s: %v", name, got, tc.want, outcome.Err(run))
		}
	}
}

// Each rule a message breaks is a result under its name, at the commit, with
// the level commitlint gives it.
func TestJudgeResults(t *testing.T) {
	for _, tc := range []struct {
		code           int
		printed, level string
		want           []string
	}{
		{errorsExitCode, failures, "error", []string{
			"subject-empty", "subject-full-stop", "type-empty", "body-empty", "signed-off-by",
		}},
		{warningsExitCode, warning, "warning", []string{"body-empty"}},
	} {
		run := outcome.NewRun("commitlint", "21.3.0")
		if err := judge(run, tc.code, tc.printed, "", commit); err != nil {
			t.Fatal(err)
		}

		if len(run.Results) != len(tc.want) {
			t.Fatalf("%d results, want %d", len(run.Results), len(tc.want))
		}

		for i, r := range run.Results {
			uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI
			if *r.RuleID != tc.want[i] || r.Level != tc.level || uri != commit {
				t.Errorf("result %d is %s %s at %s, want %s %s at %s", i, r.Level, *r.RuleID,
					uri, tc.level, tc.want[i], commit)
			}
		}
	}
}

// A run that failed is could not run for what commitlint said on stderr.
func TestJudgeReason(t *testing.T) {
	err := judge(outcome.NewRun("commitlint", "21.3.0"), 1, "", "formatter broke\n", commit)

	const want = "commitlint exited 1: formatter broke"
	if err == nil || err.Error() != want {
		t.Errorf("the reason is %v, want %s", err, want)
	}
}
