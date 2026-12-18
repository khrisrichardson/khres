// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import "testing"

func TestWithin(t *testing.T) {
	const lab = "apps/web"
	for _, tt := range []struct {
		file, dir string
		want      bool
	}{
		{lab, lab, true},
		{lab + "/base", lab, true},
		{lab + "-two", lab, false},
		{"apps/other", lab, false},
		{"apps/other", ".", true},
	} {
		if got := Within(tt.file, tt.dir); got != tt.want {
			t.Errorf("Within(%q, %q) = %v, want %v", tt.file, tt.dir, got, tt.want)
		}
	}
}
