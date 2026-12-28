// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/transform/moves"
)

// Held and current pins are a clean run. One that could not be looked up, or a
// transformer that failed, is not, and its report is still there.
func TestLookedUp(t *testing.T) {
	const down = "connection refused"

	pin := marker.Pin{File: "a/env.yaml", Purl: "pkg:npm/prettier", Version: "3.10.3"}

	for name, c := range map[string]struct {
		found    pinsreport.Found
		problems []string
		want     outcome.Outcome
	}{
		"current":    {pinsreport.Found{State: pinsreport.Current}, nil, outcome.Clean},
		"held":       {pinsreport.Found{State: pinsreport.Held}, nil, outcome.Clean},
		"unreadable": {pinsreport.Found{Why: down}, nil, outcome.CouldNotRun},
		"a problem": {
			pinsreport.Found{State: pinsreport.Current}, []string{down}, outcome.CouldNotRun,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c.found.Pin = pin
			run := outcome.NewRun("transform lookup", "v0.0.0")
			lookedUp(run, &moves.LookedUp{
				Found: []pinsreport.Found{c.found}, Problems: c.problems,
			})

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %s; want %s", got, c.want)
			}

			err := outcome.Err(run)
			if (err == nil) != (c.want == outcome.Clean) ||
				err != nil && !strings.Contains(err.Error(), down) {
				t.Errorf("Err = %v", err)
			}
		})
	}
}
