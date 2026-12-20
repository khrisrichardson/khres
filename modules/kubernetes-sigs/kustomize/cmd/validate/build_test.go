// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"testing"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/outcome"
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

// Build is clean when every kustomization builds and none is orphaned, and
// findings for a rejected build or an orphan; it examines every one.
func TestJudgeBuilds(t *testing.T) {
	for _, c := range []struct {
		name      string
		built     []string
		orphans   []string
		rejected  map[string]string
		unchanged []patchAt
		want      outcome.Outcome
		rules     []string
		artifacts int
	}{
		{"all build", []string{app}, nil, nil, nil, outcome.Clean, nil, 1},
		{
			"rejected",
			[]string{app},
			nil,
			map[string]string{app: "bad"},
			nil,
			outcome.Findings,
			[]string{"build-fails"},
			1,
		},
		{
			"orphan",
			[]string{app},
			[]string{node},
			nil,
			nil,
			outcome.Findings,
			[]string{"unbuilt-kustomization"},
			2,
		},
		{
			"a patch changes nothing",
			[]string{app},
			nil,
			nil,
			[]patchAt{unmatched},
			outcome.Findings,
			[]string{"patch-changes-nothing"},
			1,
		},
		{"nothing", nil, nil, nil, nil, outcome.CouldNotRun, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun(build, "xxh3:0000000000000000")
			judgeBuilds(run, c.built, c.orphans, c.rejected, c.unchanged)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Artifacts) != c.artifacts {
				t.Errorf("artifacts = %d, want %d", len(run.Artifacts), c.artifacts)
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
	judgeBuilds(run, []string{app}, nil, nil, []patchAt{unmatched})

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
