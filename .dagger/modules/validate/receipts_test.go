// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The files a check read are what it examined, and each finding is a result of
// its rule at its file; a check that read no file could not run.
func TestJudge(t *testing.T) {
	const (
		file = "m/tool/main.go"
		rule = "tool-module-not-generated"
	)

	for name, c := range map[string]struct {
		examined []string
		found    []checks.Finding
		want     outcome.Outcome
	}{
		"clean": {[]string{file}, nil, outcome.Clean},
		"findings": {
			[]string{file},
			[]checks.Finding{{URI: file, Rule: rule, Message: "written by hand"}},
			outcome.Findings,
		},
		"no file": {nil, nil, outcome.CouldNotRun},
	} {
		run := outcome.NewRun("validate tool-modules-generated", "v0.0.0")
		outcome.Reported(run, outcome.KindFile, c.examined...)
		judge(run, c.found)

		if got := outcome.Of(run); got != c.want {
			t.Errorf("%s: outcome = %v, want %v", name, got, c.want)
		}

		if len(run.Artifacts) != len(c.examined) || len(run.Results) != len(c.found) {
			t.Fatalf("%s: %d artifacts and %d results, want %d and %d", name,
				len(run.Artifacts), len(run.Results), len(c.examined), len(c.found))
		}

		for _, r := range run.Results {
			at := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI
			if *r.RuleID != rule || at != file {
				t.Errorf("%s: result %s at %s, want %s at %s", name, *r.RuleID, at, rule, file)
			}
		}
	}
}

// A Dagger function's link is Dagger's own: dag://#Object.function.
func TestLink(t *testing.T) {
	if got := link("Shfmt", "withFile"); got != "dag://#Shfmt.withFile" {
		t.Errorf("link() = %s", got)
	}
}
