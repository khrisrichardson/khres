// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"fmt"
	"time"
)

// day is how long a day is, which Cutoff rounds to.
const day = 24 * time.Hour

// Cutoff returns the time by which a release must have been published for a pin to move to
// it at now, when a release waits so many days: the start of now's day, in UTC, less days,
// so every run of one day has the same one. It fails for a negative age.
func Cutoff(now time.Time, days int) (time.Time, error) {
	if days < 0 {
		return time.Time{}, fmt.Errorf("releaseAgeDays is %d: a release's age is not negative", days)
	}

	return now.UTC().Truncate(day).Add(-time.Duration(days) * day), nil
}
