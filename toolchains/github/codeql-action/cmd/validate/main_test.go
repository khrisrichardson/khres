// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// TestFindings checks that each result is read with its location, rule and
// message, that one with no location still counts, that a location is named
// below the root the database was created from, and that a log with no run,
// which no analysis writes, fails rather than pass.
func TestFindings(t *testing.T) {
	const sarif = `{"runs": [{"results": [
	  {"ruleId": "actions/cache-poisoning/poisonable-step",
	   "message": {"text": "Poisonable step."},
	   "locations": [{"physicalLocation": {
	     "artifactLocation": {"uri": ".github/workflows/release.yaml"},
	     "region": {"startLine": 42}}}]},
	  {"ruleId": "r", "message": {"text": "m (a).\nm (b)."}}
	]}, {"results": []}]}`

	got, err := findings(sarif, ".")

	want := []string{
		".github/workflows/release.yaml:42: actions/cache-poisoning/poisonable-step: Poisonable step.",
		"?: r: m (a). m (b).",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("findings = %q, %v, want %q", got, err, want)
	}

	const goSarif = `{"runs": [{"results": [{"ruleId": "go/r", "message": {"text": "m"},
	   "locations": [{"physicalLocation": {
	     "artifactLocation": {"uri": "pkg/a/a.go"}, "region": {"startLine": 7}}}]}]}]}`
	if got, err := findings(goSarif, "toolchains/x/cmd/y"); err != nil ||
		!slices.Equal(got, []string{"toolchains/x/cmd/y/pkg/a/a.go:7: go/r: m"}) {
		t.Errorf("findings(below a module) = %q, %v", got, err)
	}

	if got, err := findings(`{"runs": [{"results": []}]}`, "."); err != nil || len(got) != 0 {
		t.Errorf("findings(none) = %q, %v, want none", got, err)
	}

	if _, err := findings(`{"runs": []}`, "."); err == nil {
		t.Error("findings(no run) succeeded")
	}
}
