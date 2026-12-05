// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// A version reads as a reader names it, whatever form its tag takes.
func TestVersion(t *testing.T) {
	for tag, want := range map[string]string{
		"v1.14.7":        "v1.14.7",
		"1.27.4-r0":      "1.27.4",
		"v1.0.0-beta.30": "v1.0.0-beta.30",
	} {
		if got := version(tag); got != want {
			t.Errorf("version(%q) = %q, want %q", tag, got, want)
		}
	}
}
