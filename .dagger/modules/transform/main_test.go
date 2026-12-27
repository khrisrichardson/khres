// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"
	"time"
)

// The cutoff is so many days before the start of the run's day in UTC, whatever
// its hour and zone.
func TestReleasedBefore(t *testing.T) {
	for _, now := range []time.Time{
		time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 12, 23, 59, 0, 0, time.UTC),
		time.Date(2026, 12, 12, 15, 0, 0, 0, time.FixedZone("PST", -8*60*60)),
	} {
		for days, want := range map[int]string{
			0: "2026-12-12T00:00:00Z",
			3: "2026-12-09T00:00:00Z",
			7: "2026-12-05T00:00:00Z",
		} {
			if got, err := releasedBefore(now, days); err != nil || got != want {
				t.Errorf("releasedBefore(%s, %d) = %s, %v; want %s", now, days, got, err, want)
			}
		}
	}
}

// The pin transformers get the cutoff releaseAgeDays gives, and nothing runs with a
// negative one.
func TestAttempt(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	opts, err := (&Transform{ReleaseAgeDays: 7}).attempt(now)
	if want := "2026-12-05T00:00:00Z"; err != nil || opts.ReleasedBefore != want {
		t.Errorf("attempt = %s, %v; want %s", opts.ReleasedBefore, err, want)
	}

	if opts, err = (&Transform{ReleaseAgeDays: -1}).attempt(now); err == nil {
		t.Errorf("attempt with releaseAgeDays -1 = %s, want an error", opts.ReleasedBefore)
	}
}
