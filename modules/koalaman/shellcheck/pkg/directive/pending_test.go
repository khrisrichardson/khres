// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive

import (
	"testing"
	"time"
)

// A reason with any key of a temporary directive must have them all, and holds
// through the day it names, in UTC. Any other reason stands without a date.
func TestPendingFault(t *testing.T) {
	t.Parallel()

	const whole = "pending: #123 owner:someone exp:2027-03-01"

	noon := time.Date(2027, time.March, 1, 12, 0, 0, 0, time.UTC)

	for name, tc := range map[string]struct {
		reason string
		today  time.Time
		want   string
	}{
		"standing":            {"jq's variables, not the shell's", noon, ""},
		"no reason":           {"", noon, ""},
		"a word that ends so": {"the stepowner: this one, see http://exp:80", noon, ""},
		"its last day":        {whole, noon, ""},
		"in any order":        {"exp:2027-03-01 a bug upstream owner:someone pending:#1", noon, ""},
		"the day after":       {whole, noon.Add(12 * time.Hour), Expired},
		"a last day in UTC": {
			whole, time.Date(2027, time.March, 2, 1, 0, 0, 0, time.FixedZone("", 2*60*60)), "",
		},
		"no owner":            {"pending: #123 exp:2027-03-01", noon, PendingUnstated},
		"no date":             {"pending: #123 owner:someone", noon, PendingUnstated},
		"nothing waited for":  {"owner:someone exp:2027-03-01", noon, PendingUnstated},
		"an owner alone":      {"owner:someone", noon, PendingUnstated},
		"a date alone":        {"a bug exp:2027-03-01", noon, PendingUnstated},
		"an empty owner":      {"pending: #123 exp:2027-03-01 owner:", noon, PendingUnstated},
		"another date's form": {"pending: #123 owner:someone exp:03/2027", noon, PendingUnstated},
	} {
		rule, message, faulty := pendingFault(tc.reason, tc.today)
		if rule != tc.want || faulty != (tc.want != "") || (message != "") != faulty {
			t.Errorf("%s: pendingFault = %q, %q, %v; want %q", name, rule, message, faulty, tc.want)
		}
	}
}
