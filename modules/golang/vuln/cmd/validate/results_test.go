// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// described returns nil for no result, and otherwise an error listing each, as
// uri: rule: message, for the verdict tests to read.
func described(found []result) error {
	errs := make([]error, 0, len(found))
	for _, r := range found {
		errs = append(errs, errors.New(r.uri+": "+r.rule+": "+r.message))
	}

	return errors.Join(errs...)
}

// What a pinned check examined is its artifacts; each result is one at its
// uri; a check that examined nothing could not run.
func TestJudgePinned(t *testing.T) {
	const purl = "pkg:apk/wolfi/git@2.56.1-r3"

	moved := result{purl, rulePackageFixed, "move its pin"}

	for _, c := range []struct {
		name     string
		examined []string
		found    []result
		want     outcome.Outcome
	}{
		{"clean", []string{purl}, nil, outcome.Clean},
		{"a result", []string{purl}, []result{moved}, outcome.Findings},
		{"nothing examined", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("vuln-validate packages", "v0.0.0")
			outcome.Reported(run, outcome.KindPackage, c.examined...)
			judgePinned(run, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Results) != len(c.found) {
				t.Fatalf("results = %d, want %d", len(run.Results), len(c.found))
			}

			for _, r := range run.Results {
				if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != purl {
					t.Errorf("result at %s, want %s", uri, purl)
				}
			}
		})
	}
}

// Package URLs read as written: no separator is escaped.
func TestPURLs(t *testing.T) {
	if got := wolfiPURL("git", "2.56.1-r3"); got != "pkg:apk/wolfi/git@2.56.1-r3" {
		t.Errorf("wolfiPURL = %s", got)
	}

	if got := cratePURL(pinnedCrate{"taplo-cli", "0.10.0"}); got != "pkg:cargo/taplo-cli@0.10.0" {
		t.Errorf("cratePURL = %s", got)
	}
}
