// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// version stands for the module's own version in the tests' receipts.
const version = "xxh3:0000000000000000"

// The directories are what EmptyDirectories examines, and each empty one is
// a finding; a workspace with no directory examined nothing.
func TestJudgeDirectories(t *testing.T) {
	for _, c := range []struct {
		name      string
		paths     []string
		want      outcome.Outcome
		artifacts int
	}{
		{"none empty", []string{"a/", "a/x"}, outcome.Clean, 1},
		{"one empty", []string{"a/", "a/x", "b/"}, outcome.Findings, 2},
		{"files alone", []string{"x"}, outcome.CouldNotRun, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("dagger-validate empty-directories", version)
			judgeDirectories(run, c.paths)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Artifacts) != c.artifacts {
				t.Errorf("artifacts = %d, want %d", len(run.Artifacts), c.artifacts)
			}
		})
	}
}

// A skip that names no function is a finding at dagger.toml; any other error
// could not run; no error is clean.
func TestJudgeSkips(t *testing.T) {
	unnamed := &skip.UnnamedError{Skips: []toml.Skip{{Module: "m", Action: "check", Pattern: "*"}}}

	for _, c := range []struct {
		name string
		err  error
		want outcome.Outcome
	}{
		{"every skip named", nil, outcome.Clean},
		{"a skip names nothing", unnamed, outcome.Findings},
		{"wrapped", errors.Join(errors.New("context"), unnamed), outcome.Findings},
		{"unreadable", errors.New("read the workspace's configuration"), outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("dagger-validate skips", version)
			if err := judgeSkips(run, c.err); err != nil {
				outcome.Failed(run, err)
			}

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			for _, r := range run.Results {
				if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != declaration.Config {
					t.Errorf("result at %s, want %s", uri, declaration.Config)
				}
			}
		})
	}
}

// A directory is named without the slash Directory.glob ends it with, as every
// other check names one, where it is examined and where it is found empty.
func TestJudgeDirectoriesNames(t *testing.T) {
	run := outcome.NewRun("dagger-validate empty-directories", version)
	judgeDirectories(run, []string{"c/", "c/b/"})

	names := make([]string, 0, len(run.Artifacts))
	for _, a := range run.Artifacts {
		names = append(names, *a.Location.URI)

		if a.Properties.Properties[outcome.Examined] != outcome.ExaminedReported ||
			!slices.Contains(a.Roles, "directory") {
			t.Errorf("%s = %+v, want a directory, reported", *a.Location.URI, a)
		}
	}

	if want := []string{"c", "c/b"}; !slices.Equal(names, want) {
		t.Errorf("examined %v, want %v", names, want)
	}

	if len(run.Results) != 1 ||
		*run.Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI != "c/b" {
		t.Errorf("results = %+v, want one at c/b", run.Results)
	}
}
