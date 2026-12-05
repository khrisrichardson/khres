// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// moved lists, by name, each package added, removed or at another version, and
// nothing for one that stayed.
func TestMoved(t *testing.T) {
	before := map[string]string{"busybox": "1.37.0-r1", "glibc": "2.42-r3", "gone": "1-r0"}
	after := map[string]string{"busybox": "1.37.0-r1", "glibc": "2.42-r4", "added": "2-r0"}
	want := "added added at 2-r0\nglibc 2.42-r3 → 2.42-r4\ngone removed, was 1-r0\n"
	if got := moved(before, after); got != want {
		t.Errorf("moved = %q, want %q", got, want)
	}
	if got := moved(before, before); got != "" {
		t.Errorf("moved with nothing moved = %q", got)
	}
}
