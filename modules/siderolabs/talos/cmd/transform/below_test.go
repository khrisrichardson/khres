// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// The files below a directory are named relative to it, and one beside it,
// though its name begins with the directory's, is not among them.
func TestBelow(t *testing.T) {
	files := []string{"a/x.yaml", "a/b/y.yaml", "ab/z.yaml"}

	if got, want := below("a", files), []string{"x.yaml", "b/y.yaml"}; !slices.Equal(got, want) {
		t.Errorf("below(a) = %q, want %q", got, want)
	}

	if got := below(".", files); !slices.Equal(got, files) {
		t.Errorf("below(.) = %q, want %q", got, files)
	}
}
