// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// reachedVulnerability is a vulnerability ID the tests' fixtures reach.
const reachedVulnerability = "GO-2026-0001"

// sarifOf returns a SARIF report of one govulncheck run whose results are
// results, each written as govulncheck's SARIF handler writes one.
func sarifOf(results ...string) string {
	return `{"version":"2.1.0","$schema":"https://json.schemastore.org/sarif-2.1.0.json",` +
		`"runs":[{"tool":{"driver":{"name":"govulncheck"}},"results":[` +
		strings.Join(results, ",") + `]}]}`
}

// vulnerability returns a govulncheck SARIF result for id at level.
func vulnerability(id, level string) string {
	return `{"ruleId":"` + id + `","level":"` + level + `","message":{"text":"` + id + `"}}`
}

// A run is clean when govulncheck exits 0 over some package and the code
// reaches nothing; a called symbol is findings; and every other ending could
// not run.
func TestJudge(t *testing.T) {
	packages := []string{"example.com/m"}

	for _, c := range []struct {
		name     string
		code     int
		report   string
		packages []string
		want     outcome.Outcome
	}{
		{"clean", 0, sarifOf(), packages, outcome.Clean},
		{"reached", 0, sarifOf(vulnerability(reachedVulnerability, "error")), packages, outcome.Findings},
		{"imported only", 0, sarifOf(vulnerability("GO-2026-0002", "warning")), packages, outcome.Clean},
		{"required only", 0, sarifOf(vulnerability("GO-2026-0003", "note")), packages, outcome.Clean},
		{"a failure", 1, "", packages, outcome.CouldNotRun},
		{"unreadable report", 0, "not sarif", packages, outcome.CouldNotRun},
		{"no run in the report", 0, `{"version":"2.1.0","runs":[]}`, packages, outcome.CouldNotRun},
		{"a run with no results", 0, `{"version":"2.1.0","runs":[{}]}`, packages, outcome.CouldNotRun},
		{"nothing examined", 0, sarifOf(), nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("govulncheck", "1.1.4")
			if err := judge(run, c.code, c.report, "boom", c.packages); err != nil {
				outcome.Failed(run, err)
			}

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}
		})
	}
}

// What the code does not reach stays out of the results but is named in a
// note on the invocation, so the receipt says what was left out.
func TestJudgeNotesUnreached(t *testing.T) {
	run := outcome.NewRun("govulncheck", "1.1.4")

	report := sarifOf(vulnerability(reachedVulnerability, "error"),
		vulnerability("GO-2026-0002", "warning"), vulnerability("GO-2026-0003", "note"))
	if err := judge(run, 0, report, "", []string{"example.com/m"}); err != nil {
		t.Fatal(err)
	}

	if len(run.Results) != 1 || *run.Results[0].RuleID != reachedVulnerability {
		t.Fatalf("results = %d, want GO-2026-0001 alone", len(run.Results))
	}

	var note string

	for _, n := range run.Invocations[0].ToolExecutionNotifications {
		if n.Descriptor != nil && n.Descriptor.ID != nil && *n.Descriptor.ID == unreachedID {
			note = *n.Message.Text
		}
	}

	if !strings.Contains(note, "2 ") || !strings.Contains(note, "GO-2026-0002") ||
		!strings.Contains(note, "GO-2026-0003") {
		t.Errorf("unreached note = %q, want both unreached ids", note)
	}
}

// The receipt's driver has the properties govulncheck gives its own, so its
// reader knows which database the scan used, and as of when.
func TestStateScan(t *testing.T) {
	const modified = "2026-12-22T21:03:14Z"

	report := `{"runs":[{"tool":{"driver":{"name":"govulncheck","properties":{` +
		`"db":"https://vuln.go.dev","db_last_modified":"` + modified + `"}}},"results":[]}]}`

	run := outcome.NewRun("govulncheck", "v1.9.0")
	if err := stateScan(run, report); err != nil {
		t.Fatal(err)
	}

	got := run.Tool.Driver.Properties.Properties
	if got["db"] != "https://vuln.go.dev" || got["db_last_modified"] != modified {
		t.Errorf("driver's properties = %v", got)
	}
}

// A database that does not say when it was last modified has no such time in
// the receipt, rather than the year 1 govulncheck states.
func TestStateScanUndated(t *testing.T) {
	report := `{"runs":[{"tool":{"driver":{"name":"govulncheck","properties":{` +
		`"db":"file:///vulndb","db_last_modified":"` + undated + `"}}},"results":[]}]}`

	run := outcome.NewRun("govulncheck", "v1.9.0")
	if err := stateScan(run, report); err != nil {
		t.Fatal(err)
	}

	got := run.Tool.Driver.Properties.Properties
	if _, stated := got["db_last_modified"]; stated || got["db"] != "file:///vulndb" {
		t.Errorf("driver's properties = %v, want the database and no time", got)
	}
}
