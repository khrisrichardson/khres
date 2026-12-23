// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// TestWithoutMergeSuffix checks that only a squash merge's " (#N)" at the end
// of the header goes, and the body and any other parentheses stay.
func TestWithoutMergeSuffix(t *testing.T) {
	const body = "\n\nThe body (#7).\n\nSigned-off-by: A <a@example.com>\n"
	for _, c := range []struct{ in, want string }{
		{"feat(ci): analyze the code (#31)" + body, "feat(ci): analyze the code" + body},
		{"feat(ci): analyze the code" + body, "feat(ci): analyze the code" + body},
		{"feat(ci): analyze the code (#31)", "feat(ci): analyze the code"},
		{"fix: keep (#31) inside" + body, "fix: keep (#31) inside" + body},
		{"fix: keep (#x)" + body, "fix: keep (#x)" + body},
	} {
		if got := withoutMergeSuffix(c.in); got != c.want {
			t.Errorf("withoutMergeSuffix(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
