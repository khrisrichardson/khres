// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/transform/updates"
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

// The pin transformers get the cutoff of the age the workspace's policy states, or of 3
// days, and nothing runs under a policy that cannot be read. They get the update rules of a
// source that states them.
func TestAttempt(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	opts, err := (&Transform{}).attempt(t.Context(), tree.Files{}, now)
	if want := "2026-12-09T00:00:00Z"; err != nil || opts.ReleasedBefore != want {
		t.Errorf("attempt = %s, %v; want %s", opts.ReleasedBefore, err, want)
	}

	if opts.UpdateRules != "" {
		t.Errorf("attempt without a pin has the rules %s", opts.UpdateRules)
	}

	const setter = "https://www.npmjs.com/package/widget"

	stated := tree.Files{
		"env.yaml": "A: 1.0.0 # pin: pkg:npm/widget # kpt-set: ${" + setter + "}\n",
		updates.File: "minimumReleaseAge: 7 days\npackageRules:\n- description: why\n" +
			"  matchDepNames: [pkg:npm/widget]\n" +
			"  minimumReleaseAge: 1 days\n",
	}

	opts, err = (&Transform{}).attempt(t.Context(), stated, now)
	if want := "2026-12-05T00:00:00Z"; opts.ReleasedBefore != want {
		t.Errorf("attempt in a workspace that waits 7 days = %s; want %s", opts.ReleasedBefore, want)
	}

	if want := `{"` + setter + `":{"allowedVersions":"~1.0.0","releasedBefore":` +
		`"2026-12-11T00:00:00Z"}}`; err != nil ||
		opts.UpdateRules != want {
		t.Errorf("attempt has the rules %s, %v; want %s", opts.UpdateRules, err, want)
	}

	stated[updates.File] = "minimumReleaseAge: 2 weeks\n"

	opts, err = (&Transform{}).attempt(t.Context(), stated, now)
	if err == nil {
		t.Errorf("attempt with an age in weeks = %s, want an error", opts.ReleasedBefore)
	}
}
