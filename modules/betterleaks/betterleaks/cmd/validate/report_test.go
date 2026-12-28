// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"
)

// scanned ends a report of a scan that finished and counted one finding.
const scanned = `,"scan":{"state":"complete","num_findings":1}}`

func TestResults(t *testing.T) {
	const located = `{"schema_version":"1","findings":[{"rule_id":"github-pat",` +
		`"description":"A token.","attributes":{"git.sha":"c0"},` +
		`"location":{"path":"./a.txt","start_line":2,"end_line":3}}]` + scanned

	got, err := results(located)
	if err != nil || len(got) != 1 {
		t.Fatalf("results = %v, %v; want one result", got, err)
	}

	at := got[0].Locations[0].PhysicalLocation
	if *got[0].RuleID != "github-pat" || *got[0].Message.Text != "A token. In commit c0." ||
		*at.ArtifactLocation.URI != "a.txt" ||
		*at.Region.StartLine != 2 || *at.Region.EndLine != 3 {
		t.Errorf("results = %+v at %+v", got[0], at)
	}
}

// A finding in no line, such as one of a rule for a path, is in the whole file.
func TestResultsWithoutLines(t *testing.T) {
	got, err := results(`{"schema_version":"1","findings":[{"rule_id":"pkcs12",` +
		`"description":"A key.","location":{"path":"a.p12"}}]` + scanned)
	if err != nil || len(got) != 1 {
		t.Fatalf("results = %v, %v; want one result", got, err)
	}

	if region := got[0].Locations[0].PhysicalLocation.Region; region != nil {
		t.Errorf("results = %+v; want no region", region)
	}

	if text := *got[0].Message.Text; text != "A key." {
		t.Errorf("message = %q", text)
	}
}

// A scan that found nothing has an empty list of results, and any report that does not
// say what a finished scan found is refused.
func TestResultsOfNone(t *testing.T) {
	const none = `"scan":{"state":"complete","num_findings":0}}`

	got, err := results(`{"schema_version":"1","findings":[],` + none)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("results = %v, %v; want an empty list", got, err)
	}

	for name, contents := range map[string]string{
		"nothing":            "",
		"a message":          "FTL unable to load config",
		"another schema":     `{"schema_version":"2","findings":[],` + none,
		"no schema":          `{"findings":[],` + none,
		"no scan":            `{"schema_version":"1","findings":[]}`,
		"an unfinished scan": `{"schema_version":"1","findings":[],"scan":{"state":"incomplete"}}`,
		"another count":      `{"schema_version":"1","findings":[]` + scanned,
		"a null finding":     `{"schema_version":"1","findings":[null]` + scanned,
		"a secret its provider was asked about": `{"schema_version":"1","findings":[` +
			`{"rule_id":"github-pat","analysis":{"status":"error"}}]` + scanned,
		"no rule": `{"schema_version":"1","findings":[{}]` + scanned,
	} {
		if got, err := results(contents); err == nil {
			t.Errorf("results of %s = %v; want an error", name, got)
		}
	}
}
