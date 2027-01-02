// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// TestNewest checks that the highest release version wins, in either form of
// tag name, and that prereleases, incomplete and other tags are not releases.
func TestNewest(t *testing.T) {
	for _, c := range []struct {
		tags []string
		want string
	}{
		{[]string{"v0.1.0", "refs/tags/v0.10.0", "v0.9.3"}, "v0.10.0"},
		{[]string{"v1.0.0-rc.1", "v0.2.0"}, "v0.2.0"},
		{[]string{"v1", "v1.2", "latest"}, ""},
		{nil, ""},
	} {
		if got := newest(c.tags); got != c.want {
			t.Errorf("newest(%v) = %q, want %q", c.tags, got, c.want)
		}
	}
}

// A workspace may set how many commits a plan reads, and one or more is a limit.
func TestNew(t *testing.T) {
	for most, ok := range map[int]bool{-1: false, 0: false, 1: true, 20000: true} {
		r, err := New(most)
		if (err == nil) != ok || err != nil && !strings.Contains(err.Error(), "maxCommits") {
			t.Errorf("New(%d) = %v, want it to work: %t", most, err, ok)
		}

		if ok && r.MaxCommits != most {
			t.Errorf("New(%d) reads %d commits", most, r.MaxCommits)
		}
	}
}

// As many commits as the limit are too many, one fewer is not, and the error names the setting.
func TestTooMany(t *testing.T) {
	const last = "v2.0.0"

	if err := tooMany(2, 3, last); err != nil {
		t.Errorf("tooMany of one fewer than the limit = %v", err)
	}

	for since, want := range map[string]string{
		last: "more than 2 commits since v2.0.0", "": "more than 2 commits since the first commit",
	} {
		err := tooMany(3, 3, since)
		if err == nil || !strings.Contains(err.Error(), want) ||
			!strings.Contains(err.Error(), "maxCommits") {
			t.Errorf("tooMany since %q = %v, want %q and the setting's name", since, err, want)
		}
	}
}
