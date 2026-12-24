// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// Changes finds nothing when shfmt changed what it should, and otherwise names
// its arguments.
func TestChangesFindings(t *testing.T) {
	want := changedPaths{Modified: []string{unformattedScript}}
	args := []string{"-w", unformattedScript}

	if found := changesFindings(args, want, want); len(found) != 0 {
		t.Errorf("changesFindings() of the same changes = %v, want none", found)
	}

	found := changesFindings(args, changedPaths{}, want)
	if len(found) != 1 || found[0].uri != "dag://#Shfmt.changes" ||
		!strings.Contains(found[0].message, "shfmt -w unformatted.sh changed") {
		t.Errorf("changesFindings() = %v, want one at dag://#Shfmt.changes naming its arguments", found)
	}
}
