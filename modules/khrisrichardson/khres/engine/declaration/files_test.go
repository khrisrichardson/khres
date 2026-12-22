// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"slices"
	"testing"
)

// The workspace's sources are its files but .git and what .gitignore ignores,
// all of them or those an include matches.
func TestSources(t *testing.T) {
	include := []string{"**/*.go"}

	for _, in := range [][]string{nil, include} {
		opts := sourceOptions(in)
		if !slices.Equal(opts.Include, in) || !slices.Equal(opts.Exclude, []string{".git"}) ||
			!opts.Gitignore {
			t.Errorf("sourceOptions(%q) = %+v, want it, .git out, .gitignore read", in, opts)
		}
	}
}
