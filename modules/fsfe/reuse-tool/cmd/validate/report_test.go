// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// clean is the report of a run that refused nothing.
const clean = `{"files": [{"path": "ok.sh"}], "non_compliant": {}, "summary": {"compliant": true}}`

// report returns testdata/report.json, what reuse printed of files that each miss
// something, and of license texts that no file names or that are misnamed.
func report(t *testing.T) string {
	t.Helper()

	contents, err := os.ReadFile("testdata/report.json")
	if err != nil {
		t.Fatal(err)
	}

	return string(contents)
}

// TestJudge checks that each thing reuse refuses is a finding, at the file as the
// workspace names it, or at the texts of the licenses.
func TestJudge(t *testing.T) {
	run := outcome.NewRun("reuse", "")
	if err := judge(run, notCompliant, report(t), ""); err != nil {
		t.Fatal(err)
	}

	got := make([]string, len(run.Results))
	for i, r := range run.Results {
		got[i] = *r.RuleID + " " + *r.Locations[0].PhysicalLocation.ArtifactLocation.URI
	}

	const (
		noText = "no-text LICENSES"
		unused = "unused-license LICENSES"
	)

	want := []string{
		"missing-copyright nocopyright.sh", "missing-copyright none.sh",
		"missing-license invalid.sh", "missing-license nolicense.sh", "missing-license none.sh",
		"bad-license LICENSES", "no-extension LICENSES",
		noText, noText, noText,
		unused, unused, unused,
		"invalid-license invalid.sh",
	}
	if !slices.Equal(got, want) {
		t.Errorf("judge = %q, want %q", got, want)
	}

	if len(run.Artifacts) != 8 {
		t.Errorf("judge examined %d files, want the 8 reuse names", len(run.Artifacts))
	}
}

// TestJudgeClean checks that a run that refused nothing finds nothing.
func TestJudgeClean(t *testing.T) {
	run := outcome.NewRun("reuse", "6.3.0")
	if err := judge(run, 0, clean, ""); err != nil {
		t.Fatal(err)
	}

	if got := outcome.Of(run); got != outcome.Clean {
		t.Errorf("outcome = %v, want %v", got, outcome.Clean)
	}
}

// TestJudgeCouldNotRun checks that a run reuse did not finish, or whose status, summary
// and lists disagree, is never taken for a clean one or for findings.
func TestJudgeCouldNotRun(t *testing.T) {
	const refused = `{"files": [{"path": "a"}], "summary": {"compliant": false}, "non_compliant": `

	for name, tt := range map[string]struct {
		code           int
		report, stderr string
		want           string
	}{
		"failed":              {code: 2, stderr: "bad REUSE.toml", want: "exited 2: bad REUSE.toml"},
		"no report":           {want: "read reuse's JSON"},
		"no summary":          {report: "{}", want: "no summary"},
		"clean with problems": {report: report(t), want: "exited 0 with 14 problems"},
		"problems without one": {
			code: notCompliant, report: clean, want: "exited 1 with 0 problems",
		},
		"an unknown problem": {
			code: notCompliant, report: refused + `{"new": ["a"]}}`, want: "exited 1 with 0 problems",
		},
		"a file reuse did not name": {
			code: notCompliant, report: refused + `{"read_errors": ["/mnt/b"]}}`,
			want: "none of the files it names",
		},
	} {
		t.Run(name, func(t *testing.T) {
			run := outcome.NewRun("reuse", "")

			err := judge(run, tt.code, tt.report, tt.stderr)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("judge error = %v, want it to say %q", err, tt.want)
			}
		})
	}
}
