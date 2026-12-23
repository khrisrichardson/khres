// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
)

const (
	// app and node are kustomizations the tests build.
	app  = "deploy/app"
	node = "fleet/node"
)

// unmatched is a targeted patch of app's kustomization file.
var unmatched = patchAt{
	file:  app + "/kustomization.yaml",
	patch: kustomization.Patch{Field: kustomization.PatchesField, Index: 1, Line: 7},
}

// Build is clean when every kustomization builds and every targeted patch
// changes something, and findings for a rejected build or a patch that changes
// nothing; it examines every kustomization it builds.
func TestJudgeBuilds(t *testing.T) {
	for _, c := range []struct {
		name      string
		built     []string
		rejected  map[string]string
		unchanged []patchAt
		want      outcome.Outcome
		rules     []string
		artifacts int
	}{
		{"all build", []string{app}, nil, nil, outcome.Clean, nil, 1},
		{
			"rejected",
			[]string{app},
			map[string]string{app: "bad"},
			nil,
			outcome.Findings,
			[]string{"build-fails"},
			1,
		},
		{
			"a patch changes nothing",
			[]string{app},
			nil,
			[]patchAt{unmatched},
			outcome.Findings,
			[]string{"patch-changes-nothing"},
			1,
		},
		{"nothing", nil, nil, nil, outcome.CouldNotRun, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun(build, "xxh3:0000000000000000")
			judgeBuilds(run, c.built, c.rejected, c.unchanged)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Artifacts) != c.artifacts {
				t.Errorf("artifacts = %d, want %d", len(run.Artifacts), c.artifacts)
			}

			for _, a := range run.Artifacts {
				if a.Properties.Properties[outcome.Examined] != outcome.ExaminedGiven {
					t.Errorf("%s = %v, want given: kustomize does not say it read it", *a.Location.URI,
						a.Properties.Properties)
				}
			}

			rules := make([]string, 0, len(run.Results))
			for _, r := range run.Results {
				rules = append(rules, *r.RuleID)
			}

			if fmt.Sprint(rules) != fmt.Sprint(c.rules) {
				t.Errorf("rules = %v, want %v", rules, c.rules)
			}
		})
	}
}

// An exec that fails is kustomize rejecting the kustomization; any other
// error tells nothing of it.
func TestRejection(t *testing.T) {
	exec := fmt.Errorf("build: %w", &core.ExecError{ExitCode: 1, Stderr: "no such file"})
	if said, ok := rejection(exec); !ok || said != "no such file" {
		t.Errorf("rejection(exec error) = %q, %v, want its stderr", said, ok)
	}

	if _, ok := rejection(errors.New("connection reset")); ok {
		t.Error("rejection(other error) = true, want false")
	}

	if _, ok := rejection(nil); ok {
		t.Error("rejection(nil) = true, want false")
	}
}

// An unchanged patch's result is at its line in its kustomization file.
func TestJudgeBuildsLocatesThePatch(t *testing.T) {
	run := outcome.NewRun(build, "xxh3:0000000000000000")
	judgeBuilds(run, []string{app}, nil, []patchAt{unmatched})

	location := run.Results[0].Locations[0].PhysicalLocation
	if *location.ArtifactLocation.URI != unmatched.file || *location.Region.StartLine != 7 {
		t.Errorf("location = %s:%d, want %s:7", *location.ArtifactLocation.URI,
			*location.Region.StartLine, unmatched.file)
	}
}

// A patch is unchanged only when no build it was compared in changed without
// it, and patches come back in the order builds first reached them.
func TestPatchChangesUnchanged(t *testing.T) {
	other := patchAt{file: unmatched.file, patch: kustomization.Patch{
		Field: kustomization.PatchesJSON6902Field, Index: 0, Line: 12,
	}}
	changing := patchAt{file: node + "/kustomization.yaml", patch: kustomization.Patch{
		Field: kustomization.PatchesField, Index: 0, Line: 3,
	}}

	c := patchChanges{
		order:   []patchAt{other, changing, unmatched},
		changed: map[patchAt]bool{other: false, changing: true, unmatched: false},
	}

	got := c.unchanged()
	if len(got) != 2 || got[0] != other || got[1] != unmatched {
		t.Errorf("unchanged = %+v, want other then unmatched", got)
	}
}

// BasePatches is clean or findings only when every root built. A root
// kustomize rejects could not be judged: the run could not run, names the root
// and what kustomize said, does not examine it, and keeps what others found.
func TestJudgeBases(t *testing.T) {
	const said = "missing Resource metadata"

	for _, c := range []struct {
		name      string
		judged    []string
		rejected  map[string]string
		unchanged []patchAt
		want      outcome.Outcome
		results   int
	}{
		{"all build", []string{app}, nil, nil, outcome.Clean, 0},
		{"a patch changes nothing", []string{app}, nil, []patchAt{unmatched}, outcome.Findings, 1},
		{"one rejected", []string{app}, map[string]string{node: said}, nil, outcome.CouldNotRun, 0},
		{"every one rejected", nil, map[string]string{node: said}, nil, outcome.CouldNotRun, 0},
		{
			"one rejected beside a finding",
			[]string{app},
			map[string]string{node: said},
			[]patchAt{unmatched},
			outcome.CouldNotRun,
			1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun(basePatches, "xxh3:0000000000000000")
			judgeBases(run, c.judged, c.rejected, c.unchanged)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Artifacts) != len(c.judged) {
				t.Errorf("artifacts = %d, want %d", len(run.Artifacts), len(c.judged))
			}

			if len(run.Results) != c.results {
				t.Errorf("results = %d, want %d", len(run.Results), c.results)
			}

			if len(c.rejected) == 0 {
				return
			}

			err := outcome.Err(run)
			for _, want := range []string{node, said} {
				if !strings.Contains(fmt.Sprint(err), want) {
					t.Errorf("Err = %v, want it to say %q", err, want)
				}
			}
		})
	}
}

// A patch a rejected root reaches may change that root's build, so it is not
// unchanged though every other build is the same without it.
func TestPatchChangesLeft(t *testing.T) {
	c := &patchChanges{order: []patchAt{unmatched}, changed: map[patchAt]bool{unmatched: false}}
	if got := c.unchanged(); len(got) != 1 {
		t.Fatalf("unchanged = %v, want the patch", got)
	}

	c.left = []patchAt{unmatched}
	if got := c.unchanged(); len(got) != 0 {
		t.Errorf("unchanged = %v, want none: a rejected root reaches it", got)
	}
}
