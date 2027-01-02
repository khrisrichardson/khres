// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// A release waits from the start of a day in UTC, wherever and whenever on that day it is
// asked, and for no time at all when it waits no days.
func TestCutoff(t *testing.T) {
	west := time.FixedZone("west", -int((8 * time.Hour).Seconds()))

	for _, now := range []time.Time{
		time.Date(2026, time.March, 3, 0, 0, 0, 0, time.UTC),
		time.Date(2026, time.March, 3, 23, 59, 59, 999, time.UTC),
		time.Date(2026, time.March, 2, 17, 0, 0, 0, west),
	} {
		for days, want := range map[int]time.Time{
			0: time.Date(2026, time.March, 3, 0, 0, 0, 0, time.UTC),
			3: time.Date(2026, time.February, 28, 0, 0, 0, 0, time.UTC),
		} {
			if got, err := policy.Cutoff(now, days); err != nil || !got.Equal(want) {
				t.Errorf("Cutoff(%s, %d) = %s, %v; want %s", now, days, got, err, want)
			}
		}
	}

	if got, err := policy.Cutoff(time.Now(), -1); err == nil {
		t.Errorf("Cutoff of a negative age = %s; want an error", got)
	}
}
