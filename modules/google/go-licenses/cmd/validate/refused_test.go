// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The modules the tests' module builds with.
const (
	first  = "example.com/a"
	second = "example.com/b/v2"
)

// TestJudge checks that a library under a license that is not allowed, or with none, is
// a finding, that a module whose dependencies are all allowed is clean, and that every
// other ending could not run, one that names no library of a dependency among them.
func TestJudge(t *testing.T) {
	const (
		warning = "W1227 08:00:00.0 1 library.go:101] \"example.com/a\" contains non-Go code\n"
		mit     = "Not allowed license 'MIT' found for library 'example.com/a'.\n"
		isc     = "Not allowed license 'ISC' found for library 'example.com/b/v2/part'.\n"
		gpl     = "Not allowed license 'GPL-3.0' found for library 'example.com/b/v2'.\n"
		missing = "Did not find license for library 'example.com/b/v2'.\n"
	)

	both := []string{first, second}

	for name, tt := range map[string]struct {
		code         int
		stderr       string
		dependencies []string
		want         outcome.Outcome
		rules        []string
	}{
		"allowed":     {1, warning + mit + isc, both, outcome.Clean, nil},
		"not allowed": {1, mit + gpl, both, outcome.Findings, []string{refusedRule}},
		"two licenses, one allowed": {
			1, mit + isc + gpl, both, outcome.Findings, []string{refusedRule},
		},
		"no license":            {1, mit + missing, both, outcome.Findings, []string{missingRule}},
		"a dependency not read": {1, mit, both, outcome.CouldNotRun, nil},
		"none read":             {0, "", both, outcome.CouldNotRun, nil},
		"no dependency":         {0, "", nil, outcome.Clean, nil},
		"a failure":             {1, "errors for ./...", both, outcome.CouldNotRun, nil},
		"another status":        {2, mit + isc, both, outcome.CouldNotRun, nil},
	} {
		t.Run(name, func(t *testing.T) {
			module := &GoModule{Path: "m", Allowed: []string{"ISC", "MIT"}}
			run := outcome.NewRun("go-licenses", "2.0.1")

			found, err := named(tt.code, tt.stderr, tt.dependencies)
			if err != nil {
				outcome.Failed(run, err)
			} else {
				module.judge(run, found)
			}

			if got := outcome.Of(run); got != tt.want {
				t.Errorf("outcome = %v, want %v", got, tt.want)
			}

			rules := make([]string, len(run.Results))
			for i, r := range run.Results {
				rules[i] = *r.RuleID
			}

			if !slices.Equal(rules, tt.rules) {
				t.Errorf("rules = %q, want %q", rules, tt.rules)
			}
		})
	}
}

// TestModulesOf checks that the workspace's modules, the main one and one replaced by a
// directory, are told from the others, each once, and the standard library left out.
func TestModulesOf(t *testing.T) {
	own, dependencies, err := modulesOf(`
{"ImportPath": "fmt", "Standard": true}
{"ImportPath": "example.com/b/v2/part", "Module": {"Path": "example.com/b/v2"}}
{"ImportPath": "example.com/b/v2", "Module": {"Path": "example.com/b/v2"}}
{"ImportPath": "example.com/a", "Module": {"Path": "example.com/a"}}
{"ImportPath": "example.com/beside",
 "Module": {"Path": "example.com/beside", "Replace": {"Path": "../beside"}}}
{"ImportPath": "example.com/main", "Module": {"Path": "example.com/main", "Main": true}}
`)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"example.com/beside", "example.com/main"}; !slices.Equal(own, want) {
		t.Errorf("own = %q, want %q", own, want)
	}

	if want := []string{first, second}; !slices.Equal(dependencies, want) {
		t.Errorf("dependencies = %q, want %q", dependencies, want)
	}
}
