// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The template and what omnictl says of it in the tests.
const (
	templateFile = "clusters/one.yaml"
	rejectedSaid = "1 error occurred:\n\t* error validating Kubernetes version"
)

// judge records each template validated as an artifact and each rejected one
// as a result at its path; with none rejected, the run is clean.
func TestJudge(t *testing.T) {
	examined := []string{templateFile, "clusters/two.yaml"}

	clean := outcome.NewRun("omnictl", "v1.14.2")
	outcome.Given(clean, outcome.KindFile, examined...)
	judge(clean, nil)

	if got := outcome.Of(clean); got != outcome.Clean {
		t.Errorf("clean outcome = %v, want %v", got, outcome.Clean)
	}

	if len(clean.Artifacts) != len(examined) {
		t.Errorf("artifacts = %d, want %d", len(clean.Artifacts), len(examined))
	}

	found := outcome.NewRun("omnictl", "v1.14.2")
	outcome.Given(found, outcome.KindFile, examined...)
	judge(found, []rejection{{templateFile, rejectedSaid}})

	if got := outcome.Of(found); got != outcome.Findings {
		t.Fatalf("found outcome = %v, want %v", got, outcome.Findings)
	}

	r := found.Results[0]
	if *r.RuleID != ruleRejected || *r.Message.Text != rejectedSaid ||
		*r.Locations[0].PhysicalLocation.ArtifactLocation.URI != templateFile {
		t.Errorf("result = %s %q at %s", *r.RuleID, *r.Message.Text,
			*r.Locations[0].PhysicalLocation.ArtifactLocation.URI)
	}
}

// omnictl accepts a template exiting 0, rejects one exiting rejectedExitCode,
// saying why after its "Error: ", and could not run exiting anything else.
func TestVerdict(t *testing.T) {
	if said, rejects, err := verdict(0, ""); said != "" || rejects || err != nil {
		t.Errorf("verdict(0) = %q, %v, %v; want acceptance", said, rejects, err)
	}

	said, rejects, err := verdict(rejectedExitCode, "Error: "+rejectedSaid+"\n")
	if said != rejectedSaid || !rejects || err != nil {
		t.Errorf("verdict(rejected) = %q, %v, %v; want %q", said, rejects, err, rejectedSaid)
	}

	said, rejects, err = verdict(2, "panic: nil map\n")
	if said != "" || rejects || err == nil || !strings.Contains(err.Error(), "exited 2: panic") {
		t.Errorf("verdict(2) = %q, %v, %v; want why it could not run", said, rejects, err)
	}
}
