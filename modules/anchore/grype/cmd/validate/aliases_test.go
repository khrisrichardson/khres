// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"
)

// What grype reports stands for what its database relates to it.
func TestAliasesIn(t *testing.T) {
	const advisoryID = "GHSA-1"

	got, err := aliasesIn(`{"matches":[
		{"vulnerability":{"id":"GHSA-1"},"relatedVulnerabilities":[{"id":"CVE-1"},{"id":"CVE-2"}]},
		{"vulnerability":{"id":"CVE-3"},"relatedVulnerabilities":[]}
	]}`)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{advisoryID: {"CVE-1", "CVE-2"}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("aliases = %v, want %v", got, want)
	}

	if _, err := aliasesIn("none"); err == nil {
		t.Error("it read a document that is not JSON")
	}
}
