// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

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
