// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"encoding/json"
	"strings"
	"testing"
)

// logOf returns a SARIF log of one run that holds properties beside its tool.
func logOf(properties string) string {
	return `{"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "t"}}` + properties + `}]}`
}

// A log says that its tool found nothing only by an empty list of results: one
// with none, or that is not one run, is no answer.
func TestResults_Unknown(t *testing.T) {
	for name, tt := range map[string]struct{ log, want string }{
		"no results":      {logOf(""), "no list of results"},
		"null results":    {logOf(`, "results": null`), "no list of results"},
		"a null result":   {logOf(`, "results": [null]`), "result 0 of the SARIF log is null"},
		"no runs":         {`{"version": "2.1.0"}`, "0 runs"},
		"a null run":      {`{"version": "2.1.0", "runs": [null]}`, "not one"},
		"two runs":        {`{"version": "2.1.0", "runs": [{"results": []}, {"results": []}]}`, "2 runs"},
		"an empty log":    {"", "read the SARIF log"},
		"a log cut short": {`{"version": "2.1.0", "runs": [`, "read the SARIF log"},
	} {
		results, err := Results(tt.log)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Results = %v, %v, want an error saying %q", name, results, err, tt.want)
		}
	}

	results, err := Results(logOf(`, "results": []`))
	if err != nil || results == nil || len(results) != 0 {
		t.Errorf("an empty list: Results = %v, %v, want an empty list", results, err)
	}
}

// A result states what the log does, traces and all, and a number the log
// leaves out, or one that points into a list of its run, is SARIF's default for
// not stated.
func TestResults_Stated(t *testing.T) {
	const result = `{"ruleId": "GO-1", "ruleIndex": 3, "level": "error", "message": {"text": "m"},
		"locations": [{"physicalLocation": {
			"artifactLocation": {"uri": "a.go", "index": 4},
			"region": {"startLine": 7, "charOffset": 0}}}],
		"codeFlows": [{"threadFlows": [{"locations": [{
			"executionOrder": 1, "importance": "essential", "location": {
			"physicalLocation": {"artifactLocation": {"uri": "b.go"}, "region": {"startLine": 9}}}}]}]}],
		"properties": {"index": 5}}`

	results, err := Results(logOf(`, "results": [` + result + `]`))
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := json.Marshal(results[0])
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"ruleId":"GO-1"`, `"ruleIndex":-1`, `"rank":-1`, `"level":"error"`,
		`"region":{"byteOffset":-1,"charOffset":0,"startLine":7}`,
		`"artifactLocation":{"index":-1,"uri":"a.go"}`,
		`"region":{"byteOffset":-1,"charOffset":-1,"startLine":9}`,
		`"executionOrder":1`, `"properties":{"index":5}`, `"stacks":[]`,
	} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("the result does not state %s: %s", want, encoded)
		}
	}

	run := clean()
	run.Results = results
	checkLog(t, "a result read", carriedLog(t, Err(run)), Findings)
}

// A result with no level has the one SARIF gives its kind.
func TestResults_Level(t *testing.T) {
	for properties, want := range map[string]string{
		`"kind": "fail"`:                  "warning",
		`"message": {}`:                   "warning",
		`"kind": "pass"`:                  "none",
		`"kind": "fail", "level": "note"`: "note",
	} {
		results, err := Results(logOf(`, "results": [{` + properties + `}]`))
		if err != nil {
			t.Fatal(err)
		}

		if got := results[0].Level; got != want {
			t.Errorf("{%s}: level = %q, want %q", properties, got, want)
		}
	}
}
