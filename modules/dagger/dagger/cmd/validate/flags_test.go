// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// moduleTaking returns a module whose constructor takes constructor and whose
// function run takes argument.
func moduleTaking(constructor, argument string) compatibility.Module {
	return compatibility.Module{Name: "tool", Dir: "modules/tool", Objects: []compatibility.Object{{
		Name:        "Tool",
		Constructor: &compatibility.Function{Args: []compatibility.Arg{{Name: constructor}}},
		Functions: []compatibility.Function{
			{Name: "run", Args: []compatibility.Arg{{Name: argument}}},
		},
	}}}
}

// An argument whose flag the CLI has is a finding, a constructor's too, and
// each is named; workspaces with no module examined nothing.
func TestJudgeFlags(t *testing.T) {
	for _, c := range []struct {
		name    string
		modules []compatibility.Module
		want    outcome.Outcome
		found   []string
	}{
		{"none taken", []compatibility.Module{moduleTaking("source", "outputFlag")}, outcome.Clean, nil},
		{
			"a function's",
			[]compatibility.Module{moduleTaking("source", "output")},
			outcome.Findings,
			[]string{"tool: Tool.run(output) takes the flag --output,"},
		},
		{
			"in camel case",
			[]compatibility.Module{moduleTaking("source", "noExit")},
			outcome.Findings,
			[]string{"tool: Tool.run(noExit) takes the flag --no-exit,"},
		},
		{
			"a constructor's, and a function's",
			[]compatibility.Module{moduleTaking("env", "workspace")},
			outcome.Findings,
			[]string{
				"tool: Tool(env) takes the flag --env,",
				"tool: Tool.run(workspace) takes the flag --workspace,",
			},
		},
		{"no module", nil, outcome.CouldNotRun, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("dagger-validate flags", version)
			judgeFlags(run, c.modules)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			found := make([]string, 0, len(run.Results))
			for _, r := range run.Results {
				found = append(found, *r.Message.Text)
			}

			if !slices.EqualFunc(found, c.found, strings.HasPrefix) {
				t.Errorf("found %q, want %q", found, c.found)
			}
		})
	}
}
