// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// goModFile is the go.mod the tests plant.
const goModFile = "lib/go.mod"

// The files a check read are what it examined; each finding is a result at its
// file, and its line when it has one; a check that read no file could not run.
func TestJudge(t *testing.T) {
	atLine := finding{file: goModFile, line: 3, message: "go 1.28.0"}
	atFile := finding{file: goModFile, message: "no go directive"}

	for _, c := range []struct {
		name     string
		examined []string
		found    []finding
		want     outcome.Outcome
	}{
		{"clean", []string{goModFile}, nil, outcome.Clean},
		{"findings", []string{goModFile}, []finding{atLine, atFile}, outcome.Findings},
		{"no file", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("go-validate directives", "v0.0.0")
			outcome.Reported(run, outcome.KindFile, c.examined...)
			judge(run, "go-directive-differs", c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Results) != len(c.found) {
				t.Fatalf("results = %d, want %d", len(run.Results), len(c.found))
			}

			for i, r := range run.Results {
				region := r.Locations[0].PhysicalLocation.Region
				if line := c.found[i].line; (line == 0) != (region == nil) ||
					region != nil && *region.StartLine != line {
					t.Errorf("result %d region = %v, want line %d", i, region, line)
				}
			}
		})
	}
}

// A violation is a finding at its module's go directive, or at its go.mod
// when it has none, with the violation's reason.
func TestMisdirected(t *testing.T) {
	mods := map[string][]byte{
		"lib":  []byte("module example.com/lib\n\ngo 1.28.0\n"),
		"bare": []byte("module example.com/bare\n"),
	}
	violations := []directive.Violation{
		{Dir: "lib", Directive: "1.28.0", Want: "1.27.5"},
		{Dir: "bare", Want: "1.27.5"},
	}

	got := misdirected(mods, violations)

	want := []finding{
		{file: goModFile, line: 3, message: violations[0].Reason()},
		{file: "bare/go.mod", message: violations[1].Reason()},
	}
	if !slices.Equal(got, want) {
		t.Errorf("misdirected() = %v, want %v", got, want)
	}
}

// notePrograms notes each program that has packages another repository can import.
func TestNotePrograms(t *testing.T) {
	run := outcome.NewRun("go-validate directives", "v0.0.0")
	notePrograms(run, map[string]int{".": 2, "a": 1})

	notes := run.Invocations[0].ToolExecutionNotifications
	got := make([]string, 0, len(notes))

	for _, n := range notes {
		got = append(got, *n.Message.Text)
	}

	if len(got) != 2 || !strings.HasPrefix(got[0], "go.mod counts as a program") ||
		!strings.Contains(got[1], "import 1 of its packages") {
		t.Errorf("notes = %q, want one of each module", got)
	}
}
