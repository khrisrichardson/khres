// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// claimedFile is the file the tests' generators claim.
const claimedFile = "go.sum"

// The paths a check read are what it examined; each finding is a result of
// its rule at its path; a check that read nothing could not run.
func TestJudge(t *testing.T) {
	conflict := finding{claimedFile, "claims-conflict", "a and b both write go.sum whole"}

	for _, c := range []struct {
		name     string
		examined []string
		found    []finding
		want     outcome.Outcome
	}{
		{"clean", []string{claimedFile}, nil, outcome.Clean},
		{"a finding", []string{claimedFile}, []finding{conflict}, outcome.Findings},
		{"nothing read", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("reconcile conflicts", "v0.0.0")
			judge(run, c.examined, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Results) != len(c.found) {
				t.Fatalf("results = %d, want %d", len(run.Results), len(c.found))
			}

			for i, r := range run.Results {
				if *r.RuleID != c.found[i].rule ||
					*r.Locations[0].PhysicalLocation.ArtifactLocation.URI != c.found[i].path {
					t.Errorf("result %d = %s at %s, want %+v", i, *r.RuleID,
						*r.Locations[0].PhysicalLocation.ArtifactLocation.URI, c.found[i])
				}
			}
		})
	}
}

// A conflict is a finding at its file, and a missing path one at the path,
// each with its message.
func TestFindings(t *testing.T) {
	conflicts := conflicting([]ownership.ConflictError{{File: claimedFile, Message: "both write it"}})

	want := []finding{{claimedFile, "claims-conflict", "both write it"}}
	if !slices.Equal(conflicts, want) {
		t.Errorf("conflicting() = %v, want %v", conflicts, want)
	}

	missing := discovery.MissingPathError{Name: "go/tidy", Path: "gone.txt"}
	got := gone([]discovery.MissingPathError{missing})

	if want := []finding{{"gone.txt", "path-not-there", missing.Error()}}; !slices.Equal(got, want) {
		t.Errorf("gone() = %v, want %v", got, want)
	}
}
