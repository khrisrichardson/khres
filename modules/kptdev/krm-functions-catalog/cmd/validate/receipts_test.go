// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// The files a check read are what it examined; each finding is a result at its
// file; a check that read no file examined nothing, which could not run.
func TestJudge(t *testing.T) {
	const file = "env.yaml"

	wrong := finding{file: file, message: "WOLFI_GIT should be PACKAGES_WOLFI_DEV_OS_NAME_GIT"}

	for _, c := range []struct {
		name     string
		examined []string
		found    []finding
		want     outcome.Outcome
	}{
		{"clean", []string{file}, nil, outcome.Clean},
		{"a finding", []string{file}, []finding{wrong}, outcome.Findings},
		{"no file", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("krm-functions-catalog-validate keys", "v0.0.0")
			outcome.Reported(run, outcome.KindFile, c.examined...)
			judge(run, "key-mirrors-no-setter", c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Results) != len(c.found) {
				t.Fatalf("results = %d, want %d", len(run.Results), len(c.found))
			}

			for _, r := range run.Results {
				if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != file {
					t.Errorf("result at %s, want %s", uri, file)
				}
			}
		})
	}
}

// A check of two rules keeps what each found.
func TestJudgeTwice(t *testing.T) {
	run := outcome.NewRun("krm-functions-catalog-validate setters", "v0.0.0")
	outcome.Reported(run, outcome.KindFile, firstFile)
	judge(run, "one", []finding{{file: firstFile, message: "one"}})
	judge(run, "two", nil)
	judge(run, "three", []finding{{file: firstFile, message: "three"}})

	if len(run.Results) != 2 || outcome.Of(run) != outcome.Findings {
		t.Errorf("results = %d, outcome %v; want 2, findings", len(run.Results), outcome.Of(run))
	}
}

// firstFile and secondFile are files the tests pin in, the second first in order.
const (
	firstFile  = "b.yaml"
	secondFile = "a.yaml"
)

// Each file holding a pin is examined once, in order.
func TestPinFiles(t *testing.T) {
	got := pinFiles([]khrespins.Pin{{File: firstFile}, {File: secondFile}, {File: firstFile}})
	if want := []string{secondFile, firstFile}; !slices.Equal(got, want) {
		t.Errorf("pinFiles() = %v, want %v", got, want)
	}
}
