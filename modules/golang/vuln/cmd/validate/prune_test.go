// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

const pruneInput = `# The list's own comment.
accepted:
- binary: cosign
  id: GO-2026-0001
  reason: |-
    Reached, and no tagged release fixes it.
- binary: grype
  id: GO-2026-0002
  reason: |-
    No binary reaches it any more.
- binary: syft
  id: GO-2026-0003
  reason: |-
    A tagged release fixes it now.
- crate: taplo-cli
  ids:
  - GHSA-0001
  - RUSTSEC-0002
  reason: |-
    One ID is gone.
- crate: other
  ids:
  - RUSTSEC-0003
  reason: |-
    Every ID is gone.
`

// TestPrune checks that prune drops each entry and ID that no longer holds,
// keeps the rest as written, and leaves a list it drops nothing from as it was.
func TestPrune(t *testing.T) {
	binaries := make([]finding, 0, 3)
	binaries = append(binaries,
		finding{binary: "cosign", id: "GO-2026-0001"},
		finding{binary: "syft", id: "GO-2026-0003", fixed: true})
	crates := make([]lockFinding, 0, 3)
	crates = append(crates, lockFinding{kind: crateKind, owner: taplo, id: "GHSA-0001"})

	got, err := prune(pruneInput, binaries, crates)
	if err != nil {
		t.Fatal(err)
	}

	want := `# The list's own comment.
accepted:
- binary: cosign
  id: GO-2026-0001
  reason: |-
    Reached, and no tagged release fixes it.
- crate: taplo-cli
  ids:
  - GHSA-0001
  reason: |-
    One ID is gone.
`
	if got != want {
		t.Errorf("prune =\n%s\nwant\n%s", got, want)
	}

	crates = append(crates, lockFinding{kind: crateKind, owner: taplo, id: "RUSTSEC-0002"},
		lockFinding{kind: crateKind, owner: "other", id: "RUSTSEC-0003"})
	binaries = append(binaries, finding{binary: "grype", id: "GO-2026-0002"})

	binaries[1].fixed = false
	if same, sameErr := prune(pruneInput, binaries, crates); sameErr != nil || same != pruneInput {
		t.Errorf("prune keeping all = %q, %v", same, sameErr)
	}

	if empty, emptyErr := prune(pruneInput, nil, nil); emptyErr != nil ||
		!strings.HasSuffix(empty, "accepted: []\n") {
		t.Errorf("prune dropping all = %q, %v", empty, emptyErr)
	}
}
