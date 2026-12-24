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
		} {
			if got, err := releasedBefore(now, days); err != nil || got != want {
				t.Errorf("releasedBefore(%s, %d) = %s, %v; want %s", now, days, got, err, want)
			}
		}
	}

	if got, err := releasedBefore(time.Now(), -1); err == nil {
		t.Errorf("releasedBefore(now, -1) = %s, want an error", got)
	}
}
