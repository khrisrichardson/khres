// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// A second publish that pushes nothing is what a published image calls for, and each
// manifest it pushes is named.
func TestPublishedFindings(t *testing.T) {
	pushed := []string{"image", "signature", "attestation"}

	if got := publishedFindings(pushed, len(pushed)); len(got) != 0 {
		t.Errorf("publishedFindings = %+v; want none", got)
	}

	got := publishedFindings(pushed, 1)
	if len(got) != 1 || got[0].Rule != rulePublished ||
		!strings.Contains(got[0].Message, "pushed signature, attestation:") {
		t.Errorf("publishedFindings = %+v; want one that names the last two", got)
	}
}
