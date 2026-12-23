// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// How a run ended is told beside its changes: a refused pin is a finding, and
// one that could not be judged is could not run, whose reason names the
// refused ones too.
func TestAppliedOf(t *testing.T) {
	const (
		down    = "pkg:github/o/down at v1: connection refused"
		message = "no tag v9"
	)

	refused := []pinsapply.Refusal{
		{File: projectPath, Rule: pinsapply.RuleMissing, Message: message},
	}
	written := map[string]string{"other": "moved"}

	for _, c := range []struct {
		name   string
		result pinsapply.Result
		want   outcome.Outcome
		says   []string
	}{
		{"every pin moved", pinsapply.Result{Written: written}, outcome.Clean, nil},
		{
			"one refused",
			pinsapply.Result{Written: written, Refused: refused},
			outcome.Findings,
			[]string{projectPath, pinsapply.RuleMissing, message},
		},
		{
			"one not judged",
			pinsapply.Result{Written: written, Unjudged: []string{down}},
			outcome.CouldNotRun,
			[]string{down},
		},
		{
			"both",
			pinsapply.Result{Written: written, Refused: refused, Unjudged: []string{down}},
			outcome.CouldNotRun,
			[]string{down, projectPath, pinsapply.RuleMissing, message},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.result.Examined = []string{projectPath}
			run := outcome.NewRun("transform apply", "v0.0.0")
			receive(run, &c.result)

			got, err := appliedOf(run, nil)
			if err != nil {
				t.Fatal(err)
			}

			if got.Outcome != c.want.String() || (got.Reason == "") != (c.want == outcome.Clean) {
				t.Errorf("appliedOf = %+v; want %s", got, c.want)
			}

			for _, want := range c.says {
				if !strings.Contains(got.Reason, want) || !strings.Contains(got.Receipt, "invocations") {
					t.Errorf("appliedOf = %+v; want its reason to say %q", got, want)
				}
			}
		})
	}
}
