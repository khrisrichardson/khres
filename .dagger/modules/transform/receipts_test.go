// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// projectPath is the project the tests examine.
const projectPath = "modules/o/r"

// shfmtRun is the DAG link of the function that runs shfmt.
const shfmtRun = "dag://#Shfmt.run"

// What a check read or ran is what it examined; each finding is a result of
// its rule at its uri; a check that examined nothing could not run.
func TestJudge(t *testing.T) {
	missing := finding{projectPath, "readme-missing", "no README.md"}

	for _, c := range []struct {
		name     string
		examined []string
		found    []finding
		want     outcome.Outcome
	}{
		{"clean", []string{projectPath}, nil, outcome.Clean},
		{"a finding", []string{projectPath}, []finding{missing}, outcome.Findings},
		{"nothing examined", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("transform layout", "v0.0.0")
			outcome.Reported(run, outcome.KindDirectory, c.examined...)
			judge(run, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Results) != len(c.found) {
				t.Fatalf("results = %d, want %d", len(run.Results), len(c.found))
			}

			for i, r := range run.Results {
				uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI
				if *r.RuleID != c.found[i].rule || uri != c.found[i].uri {
					t.Errorf("result %d = %s at %s, want %+v", i, *r.RuleID, uri, c.found[i])
				}
			}
		})
	}
}

// A Dagger function's link is Dagger's own: dag://#Object.function.
func TestLink(t *testing.T) {
	if got := link("Shfmt", "withFile"); got != "dag://#Shfmt.withFile" {
		t.Errorf("link() = %s", got)
	}
}

// Arguments finds nothing when each case prints what it should, and otherwise
// each case that does not, at the function that ran it.
func TestArgumentsFindings(t *testing.T) {
	flag := passedArguments("-l")
	scan := "argument scan\n" + passedArguments()
	formatted := "if true; then\n\techo a\nfi\n"

	called, found := argumentsFindings(flag, scan, formatted, formatted)
	if len(found) != 0 {
		t.Errorf("argumentsFindings() of right output = %v, want none", found)
	}

	slices.Sort(called)

	if want := []string{
		shfmtRun, "dag://#Shfmt.withDirectory", "dag://#Shfmt.withFile",
		"dag://#Shfmt.withSecretFile", "dag://#Shfmt.withSecretVariable", "dag://#Shfmt.withStdin",
		"dag://#Syft.scan", "dag://#SyftCommand.stdout", "dag://#SyftCommand.withDirectory",
		"dag://#SyftCommand.withFile", "dag://#SyftCommand.withSecretFile",
		"dag://#SyftCommand.withSecretVariable",
	}; !slices.Equal(slices.Compact(called), want) {
		t.Errorf("argumentsFindings() called %v, want %v", called, want)
	}

	_, found = argumentsFindings(
		"argument -l\n", "argument scan\n", "if true;then\n", "")

	uris := make([]string, 0, len(found))
	for _, f := range found {
		uris = append(uris, f.uri)

		if f.rule != ruleArguments {
			t.Errorf("rule = %s, want %s", f.rule, ruleArguments)
		}
	}

	want := []string{
		shfmtRun, "dag://#Syft.scan", shfmtRun, "dag://#Shfmt.withStdin",
	}
	if !slices.Equal(uris, want) {
		t.Errorf("argumentsFindings() at %v, want %v", uris, want)
	}
}

// Changes finds nothing when shfmt changed what it should, and otherwise names
// its arguments.
func TestChangesFindings(t *testing.T) {
	want := changedPaths{Modified: []string{unformattedScript}}
	args := []string{"-w", unformattedScript}

	if found := changesFindings(args, want, want); len(found) != 0 {
		t.Errorf("changesFindings() of the same changes = %v, want none", found)
	}

	found := changesFindings(args, changedPaths{}, want)
	if len(found) != 1 || found[0].uri != "dag://#Shfmt.changes" ||
		!strings.Contains(found[0].message, "shfmt -w unformatted.sh changed") {
		t.Errorf("changesFindings() = %v, want one at dag://#Shfmt.changes naming its arguments", found)
	}
}
