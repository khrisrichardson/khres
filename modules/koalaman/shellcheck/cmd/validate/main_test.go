// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"testing"
)

// The captures in testdata are ShellCheck v0.12.0's json1 output, verbatim, the release
// env.yaml pins, run on a script with one finding and on one with none.

func TestResults(t *testing.T) {
	findings, err := os.ReadFile("testdata/json1-findings.txt")
	if err != nil {
		t.Fatal(err)
	}

	got, err := results(string(findings))
	if err != nil || len(got) != 1 {
		t.Fatalf("results of a capture with one comment = %+v, %v", got, err)
	}

	where := got[0].Locations[0].PhysicalLocation
	if *got[0].RuleID != "SC2086" || *where.ArtifactLocation.URI != "planted.sh" ||
		*where.Region.StartLine != 2 || *got[0].Message.Text == "" {
		t.Errorf("results = %+v, want SC2086 at planted.sh:2 with its message", got[0])
	}

	clean, err := os.ReadFile("testdata/json1-clean.txt")
	if err != nil {
		t.Fatal(err)
	}

	if got, err := results(string(clean)); err != nil || len(got) != 0 {
		t.Errorf("results of a clean capture = %+v, %v; want none and no error", got, err)
	}
}

// Output that is not ShellCheck's json1 is an error, never no results.
func TestResultsRefusesOtherOutput(t *testing.T) {
	for _, stdout := range []string{"", "planted.sh:2:6: note: Double quote", "{}", `{"comment":[]}`} {
		if got, err := results(stdout); err == nil {
			t.Errorf("results(%q) = %+v; want an error", stdout, got)
		}
	}
}
