// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// yamlFile and binaryFile are files the tests' checks read.
	yamlFile   = "a.yaml"
	binaryFile = "bin/x"
)

// A check is clean when it read some file and found nothing, findings when it
// found something, and could not run when it read nothing.
func TestJudge(t *testing.T) {
	marker := hit{file: yamlFile, line: 3, text: "marker"}

	for _, c := range []struct {
		name     string
		examined []string
		found    []hit
		want     outcome.Outcome
	}{
		{"clean", []string{yamlFile}, nil, outcome.Clean},
		{"a hit", []string{yamlFile}, []hit{marker}, outcome.Findings},
		{"nothing read", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("git-validate conflict-markers", "xxh3:0000000000000000")
			outcome.Reported(run, outcome.KindFile, c.examined...)
			judge(run, conflictMarker, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}
		})
	}
}

// A hit at a line is located there; one of a whole file is located at the
// file alone.
func TestJudgeLocates(t *testing.T) {
	run := outcome.NewRun("git-validate executables", "xxh3:0000000000000000")
	outcome.Reported(run, outcome.KindFile, yamlFile, binaryFile)
	judge(run, executableBinary, []hit{
		{file: yamlFile, line: 3, text: "marker"},
		{file: binaryFile, text: "an executable binary, ELF"},
	})

	if len(run.Artifacts) != 2 {
		t.Errorf("artifacts = %d, want 2", len(run.Artifacts))
	}

	at := run.Results[0].Locations[0].PhysicalLocation
	if *at.ArtifactLocation.URI != yamlFile || at.Region == nil || *at.Region.StartLine != 3 {
		t.Errorf("first result at %v, want a.yaml:3", at)
	}

	whole := run.Results[1].Locations[0].PhysicalLocation
	if *whole.ArtifactLocation.URI != binaryFile || whole.Region != nil {
		t.Errorf("second result at %v, want bin/x alone", whole)
	}

	if *run.Results[1].RuleID != executableBinary {
		t.Errorf("rule = %s, want %s", *run.Results[1].RuleID, executableBinary)
	}
}

// Every file is read for a binary; only one with a magic number is a hit.
func TestExecutables(t *testing.T) {
	if found, read := executables("a.txt", []byte("text")); !read || len(found) != 0 {
		t.Errorf("executables(text) = %v, %v, want read and nothing", found, read)
	}

	found, read := executables("x", []byte("\x7fELF\x02\x01\x01"))
	if !read || len(found) != 1 || found[0].line != 0 {
		t.Errorf("executables(ELF) = %v, %v, want one hit of the whole file", found, read)
	}
}
