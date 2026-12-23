// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package formatter

import "testing"

// A generator that found nothing says what to do about it, by the names
// dagger.toml knows it by.
func TestAdvice(t *testing.T) {
	const want = "found no Go file: mend the search, or, when the workspace holds none, " +
		"add format to generate.skip of a-transform in dagger.toml"

	got := Generator("format").advice("a-transform", "Go file")
	if got.Error() != want {
		t.Errorf("advice = %q; want %q", got, want)
	}
}
