// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import "testing"

// Check admits what releases count and refuses the rest: a header conform's
// own grammar would admit, such as one with an uppercase scope, fails here.
func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		message string
		ok      bool
	}{
		{"feat(dagger): add a check\n\nBody.\n", true},
		{"fix!: drop an argument (#31)\n\nBody.\n", true},
		{"docs: say why", true},
		{"feature: add a check", false},
		{"feat(Dagger): add a check", false},
		{"Add a check", false},
		{"feat(a)(b): add a check", false},
	} {
		if err := Check(tc.message); (err == nil) != tc.ok {
			t.Errorf("Check(%q) = %v, want ok %v", tc.message, err, tc.ok)
		}
	}
}
