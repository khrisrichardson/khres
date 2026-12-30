// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cutoff_test

import (
	"slices"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/cutoff"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// The cutoff is so many days before the start of the run's day in UTC, whatever its hour and
// zone: those the workspace's update policy states, or 3.
func TestOf(t *testing.T) {
	for _, now := range []time.Time{
		time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 12, 23, 59, 0, 0, time.UTC),
		time.Date(2026, 12, 12, 15, 0, 0, 0, time.FixedZone("PST", -8*60*60)),
	} {
		for stated, want := range map[string]string{
			"":                            "2026-12-09T00:00:00Z",
			"minimumReleaseAge: 0 days\n": "2026-12-12T00:00:00Z",
			"minimumReleaseAge: 7 days\n": "2026-12-05T00:00:00Z",
		} {
			source := tree.Files{policy.File: stated}

			got, ruled, err := cutoff.Of(t.Context(), source, now)
			if err != nil || got != want || len(ruled) != 0 {
				t.Errorf("Of(%q, %s) = %s, %q, %v; want %s", stated, now, got, ruled, err, want)
			}
		}
	}

	unread := tree.Files{policy.File: "minimumReleaseAge: 2 weeks\n"}
	if got, _, err := cutoff.Of(t.Context(), unread, time.Now()); err == nil {
		t.Errorf("Of an age in weeks = %s, want an error", got)
	}
}

// A requirement that a rule states an age for has a cutoff of its own, in the go.mod the
// rule is about, until the day the rule holds until.
func TestOf_Rules(t *testing.T) {
	const requires = "\ngo 1.26.0\n\nrequire (\n\texample.com/Team/a v1.0.0\n" +
		"\texample.com/b v1.0.0\n)\n"

	source := tree.Files{
		"go.mod":     "module example.com/m\n" + requires,
		"lib/go.mod": "module example.com/m/lib\n" + requires,
		policy.File: "minimumReleaseAge: 7 days\npackageRules:\n" +
			"- description: a\n  matchDepNames: [pkg:golang/example.com/team/a]\n" +
			"  minimumReleaseAge: 1 day\n" +
			"- description: b in the library\n  matchDepNames: [pkg:golang/example.com/b]\n" +
			"  matchFileNames: [lib/go.mod]\n  matchJsonata: [\"$now() < '2027-06-01'\"]\n" +
			"  minimumReleaseAge: 30 days\n",
	}
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	floored, ruled, err := cutoff.Of(t.Context(), source, now)
	if err != nil || floored != "2026-12-05T00:00:00Z" {
		t.Errorf("the workspace's cutoff is %s, %v; want that of 7 days", floored, err)
	}

	slices.Sort(ruled)

	if want := []string{
		". example.com/Team/a 2026-12-11T00:00:00Z",
		"lib example.com/Team/a 2026-12-11T00:00:00Z",
		"lib example.com/b 2026-11-12T00:00:00Z",
	}; !slices.Equal(ruled, want) {
		t.Errorf("the requirements with a cutoff of their own are %q; want %q", ruled, want)
	}

	_, ruled, err = cutoff.Of(t.Context(), source, now.AddDate(1, 0, 0))
	if err != nil || len(ruled) != 2 {
		t.Errorf("once the rule's day has passed %q, %v have one; want a's alone", ruled, err)
	}
}
