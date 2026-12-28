// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package script_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"
)

// Listed reads one path a line, drops the ./ shfmt prefixes and skips blank
// lines, and a listing with no script is no file.
func TestListed(t *testing.T) {
	got := script.Listed("./a.sh\n\nbin/b\n./c/d.bash")
	if want := []string{"a.sh", "bin/b", "c/d.bash"}; !slices.Equal(got, want) {
		t.Errorf("Listed = %q, want %q", got, want)
	}

	if got = script.Listed(""); got != nil {
		t.Errorf("Listed of nothing = %q, want none", got)
	}
}
