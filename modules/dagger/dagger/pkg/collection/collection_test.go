// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package collection

import (
	"slices"
	"testing"
)

func TestReached(t *testing.T) {
	const lib = "lib"

	replaces := map[string][]string{
		"a": {lib, "b"},
		"b": {lib},
		lib: {"base"},
		"c": nil,
	}
	if got, want := reached("a", replaces), []string{"a", "b", "base", lib}; !slices.Equal(got, want) {
		t.Errorf("reached(a) = %v, want %v", got, want)
	}

	if got, want := reached("c", replaces), []string{"c"}; !slices.Equal(got, want) {
		t.Errorf("reached(c) = %v, want %v", got, want)
	}

	cyclic := map[string][]string{"x": {"y"}, "y": {"x"}}
	if got, want := reached("x", cyclic), []string{"x", "y"}; !slices.Equal(got, want) {
		t.Errorf("reached(x) = %v, want %v", got, want)
	}
}
