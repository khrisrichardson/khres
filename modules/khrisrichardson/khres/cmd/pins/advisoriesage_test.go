// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/pins/floors"
)

// Advisories are too old from the fifteenth day after the one they were written, whatever the
// hour and the time zone of either, and only a file that says when can be judged.
func TestAdvisoriesAge(t *testing.T) {
	const written = `{"askedOn": "2026-12-01"}`

	west := time.FixedZone("west", -8*60*60)

	for name, c := range map[string]struct {
		file string
		now  time.Time
		want outcome.Outcome
		says string
	}{
		"the same day": {
			file: written, now: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), want: outcome.Clean,
		},
		"14 days, at the end of the day": {
			file: written, now: time.Date(2026, 12, 15, 23, 59, 59, 0, time.UTC), want: outcome.Clean,
		},
		"15 days, at its start": {
			file: written, now: time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC), want: outcome.Findings,
			says: "advisories.json was written on 2026-12-01, 15 days ago",
		},
		"15 days, on the day before in the west": {
			file: written, now: time.Date(2026, 12, 15, 16, 0, 0, 0, west), want: outcome.Findings,
			says: "15 days ago",
		},
		"a day still to come": {
			file: written, now: time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC),
			want: outcome.CouldNotRun, says: "2026-12-01, a day still to come",
		},
		"no day": {
			file: "{}", want: outcome.CouldNotRun, says: "does not say when it was written",
		},
		"a day that is none": {
			file: `{"askedOn": "today"}`, want: outcome.CouldNotRun, says: "the day of the advisories",
		},
		"no file": {want: outcome.CouldNotRun, says: "there is no advisories.json"},
	} {
		source := tree.Files{}
		if c.file != "" {
			source[floors.File] = c.file
		}

		run := outcome.NewRun("pins advisories-age", "v0.0.0")
		if err := judgeAge(t.Context(), run, source, c.now); err != nil {
			outcome.Failed(run, err)
		}

		said := ""
		if err := outcome.Err(run); err != nil {
			said = err.Error()
		}

		if got := outcome.Of(run); got != c.want || !strings.Contains(said, c.says) {
			t.Errorf("%s: %v, %q; want %v, with %q", name, got, said, c.want, c.says)
		}
	}
}
