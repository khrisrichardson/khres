// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toolchain

import "testing"

func TestSourceFile(t *testing.T) {
	const commit = "e3d06c54f00dd1d4a29d4d3a4d0b1d8b5e1c2a3b"
	for contents, want := range map[string]string{
		"{tag}":       "v1.14.8",
		"{commit:8}":  "e3d06c54",
		"{commit}":    commit,
		"{commit:99}": commit,
		"siderolabs":  "siderolabs",
	} {
		if got := SourceFile(contents, "v1.14.8", commit); got != want {
			t.Errorf("SourceFile(%q) = %q, want %q", contents, got, want)
		}
	}
}
