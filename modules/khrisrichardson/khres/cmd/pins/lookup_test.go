// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/pins/lookups"
)

// A rule whose day has passed is named beside the report, and so is an internal host that a
// registry led to. Neither is a fault.
func TestLookedUpAs_Passed(t *testing.T) {
	source := tree.Files{policy.File: "packageRules:\n- description: v4 breaks the tables\n" +
		"  matchDepNames: [pkg:npm/prettier]\n  allowedVersions: < 4.0.0\n" +
		"  matchJsonata: [\"$now() < '2027-06-01'\"]\n"}
	day := time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)

	for now, says := range map[time.Time]string{
		day.Add(-time.Second): "", day: "(v4 breaks the tables) held until 2027-06-01",
	} {
		run := outcome.NewRun("pins lookup", "v0.0.0")
		lookedUp(run, &lookups.LookedUp{Found: []pinsreport.Found{{
			State: pinsreport.Current, Pin: marker.Pin{File: "a/env.yaml"},
		}}})

		const (
			led, ignored = "one.example led to ten.example", "_auth is not supported"
			unused       = "registry.example"
		)

		l, err := lookedUpAs(t.Context(), run, &lookups.LookedUp{
			InternalHosts: []string{led}, Ignored: []string{ignored},
			UnusedRoots: []string{unused},
		}, "{}", source, now)
		if err != nil {
			t.Fatal(err)
		}

		if (l.Passed == "") != (says == "") || !strings.HasSuffix(l.Passed, says) ||
			l.Outcome != outcome.Clean.String() || l.Reason != "" || l.InternalHosts != led ||
			l.IgnoredSettings != ignored || l.UnusedCertificates != unused {
			t.Errorf("at %s: %s for %q, passed %q; want it clean, and %q", now, l.Outcome, l.Reason,
				l.Passed, says)
		}
	}
}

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
			run := outcome.NewRun("pins lookup", "v0.0.0")
			lookedUp(run, &lookups.LookedUp{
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
