// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import "testing"

// TestCompareApk_Ordering checks apk's version ordering against what apk
// version -t answers for each pair. It includes a case Wolfi publishes:
// ncurses as both 6.6.20261121-r0 and 6.6_p20251230-r7. Under apk's rules the
// extra numeric component wins, so a comparison that split on dots and
// compared "6" with "6_p20251230" as strings would move ncurses back eleven
// months. And 1.0 > 1.0_rc1, which github.com/knqyf263/go-apk-version got
// wrong.
func TestCompareApk_Ordering(t *testing.T) {
	for _, tc := range []struct{ newer, older string }{
		{"6.6.20261121-r0", "6.6_p20251230-r7"},
		{"2.54.0-r0", "2.52.1-r0"},
		{"10.2_p1-r1", "10.2-r1"},
		{"1.0-r1", "1.0-r0"},
		{"1.0", "1.0_rc1"},
		{"1.0a", "1.0"},
	} {
		if compareApk(tc.newer, tc.older) <= 0 {
			t.Errorf("%s is not newer than %s", tc.newer, tc.older)
		}

		if compareApk(tc.older, tc.newer) >= 0 {
			t.Errorf("%s is not older than %s", tc.older, tc.newer)
		}
	}
}
