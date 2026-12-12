// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"
	"time"
)

// TestReleasedBefore checks that the cutoff is releaseAge before the start of
// the run's day in UTC, whatever its hour and zone.
func TestReleasedBefore(t *testing.T) {
	const want = "2026-12-09T00:00:00Z"
	for _, now := range []time.Time{
		time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 12, 23, 59, 0, 0, time.UTC),
		time.Date(2026, 12, 12, 15, 0, 0, 0, time.FixedZone("PST", -8*60*60)),
	} {
		if got := releasedBefore(now); got != want {
			t.Errorf("releasedBefore(%s) = %s, want %s", now, got, want)
		}
	}
}
