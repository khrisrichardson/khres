// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// gitRoot is the module of a KRM function the tests build.
	gitRoot = "tools/git"
	// sameDigest and otherDigest are two digests a build may give.
	sameDigest  = "sha256:aaaa"
	otherDigest = "sha256:bbbb"
)

// A function is reproducible when its two builds give the same binary and
// the same image; a pair that differs is findings; and a function not built
// twice, or no function at all, could not run.
func TestJudge(t *testing.T) {
	same := []string{sameDigest, sameDigest}
	apart := []string{sameDigest, otherDigest}

	for _, c := range []struct {
		name  string
		built []builds
		want  outcome.Outcome
		found int
	}{
		{"reproducible", []builds{{gitRoot, same, same}}, outcome.Clean, 0},
		{"binary differs", []builds{{gitRoot, apart, same}}, outcome.Findings, 1},
		{"image differs", []builds{{gitRoot, same, apart}}, outcome.Findings, 1},
		{"both differ", []builds{{gitRoot, apart, apart}}, outcome.Findings, 2},
		{"one build", []builds{{gitRoot, same[:1], same[:1]}}, outcome.CouldNotRun, 0},
		{"no function", nil, outcome.CouldNotRun, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun(reproducible, "xxh3:0000000000000000")
			if err := judge(run, c.built); err != nil {
				outcome.Failed(run, err)
			}

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Results) != c.found {
				t.Errorf("results = %d, want %d", len(run.Results), c.found)
			}
		})
	}
}

// A result names the function's module and the rule of what differs.
func TestJudgeLocatesTheModule(t *testing.T) {
	run := outcome.NewRun(reproducible, "xxh3:0000000000000000")

	err := judge(run, []builds{{
		gitRoot,
		[]string{sameDigest, sameDigest},
		[]string{sameDigest, otherDigest},
	}})
	if err != nil {
		t.Fatal(err)
	}

	r := run.Results[0]
	if *r.RuleID != "image-differs" {
		t.Errorf("rule = %s, want image-differs", *r.RuleID)
	}

	if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != gitRoot {
		t.Errorf("location = %s, want %s", uri, gitRoot)
	}
}
