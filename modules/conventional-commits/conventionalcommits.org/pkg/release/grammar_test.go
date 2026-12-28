// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
)

// Check admits what releases count, of any type, and refuses the rest, such as
// a header with an uppercase scope.
func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		message string
		ok      bool
	}{
		{"feat(dagger): add a check\n\nBody.\n", true},
		{"fix!: drop an argument (#31)\n\nBody.\n", true},
		{"docs: say why", true},
		{"build: add a check", true},
		{"feat(Dagger): add a check", false},
		{"Add a check", false},
		{"feat(a)(b): add a check", false},
	} {
		if err := release.Check(tc.message); (err == nil) != tc.ok {
			t.Errorf("Check(%q) = %v, want ok %v", tc.message, err, tc.ok)
		}
	}
}
