// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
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

// A move names a directory and a module at a version, and nothing a shell or go get would
// read as more than that.
func TestOneMove(t *testing.T) {
	for move, want := range map[string]bool{
		". golang.org/x/mod@v0.30.0":                             true,
		"modules/a/b github.com/o/x/v2@v2.0.0-rc.1":              true,
		"a k8s.io/client-go@v0.0.0-20261201000000-0123456789ab":  true,
		"a github.com/o/x@v3.0.0+incompatible":                   true,
		"golang.org/x/mod@v0.30.0":                               false,
		"a golang.org/x/mod":                                     false,
		"a golang.org/x/mod@latest":                              false,
		"a -u@v1.0.0":                                            false,
		"a golang.org/x/mod@v0.30.0 golang.org/x/net@v0.1.0":     false,
		"a golang.org/x/mod@v0.30.0\nb golang.org/x/mod@v0.30.0": false,
	} {
		if got := oneMove.MatchString(move); got != want {
			t.Errorf("oneMove matches %q: %t; want %t", move, got, want)
		}
	}
}

// A module's path is its directory of versions, with a capital written as a proxy does.
func TestHeldPaths(t *testing.T) {
	got, err := heldPaths([]string{"example.com/!team/app/@v/", "example.com/lib/v2/@v"})
	if want := []string{"example.com/Team/app", "example.com/lib/v2"}; err != nil ||
		!slices.Equal(got, want) {
		t.Errorf("heldPaths = %q, %v; want %q", got, err, want)
	}

	if got, err := heldPaths([]string{"example.com/Team/@v"}); err == nil {
		t.Errorf("heldPaths of an unescaped path = %q, want an error", got)
	}
}
