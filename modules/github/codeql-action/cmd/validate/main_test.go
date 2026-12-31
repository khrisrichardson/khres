// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// noted is what CodeQL notes of a scan that read a.go and go.mod: each, and more that
	// does not bear on what it read.
	noted = `{"level": "none", "message": {"text": ""},
	    "descriptor": {"id": "go/diagnostics/successfully-extracted-files"},
	    "locations": [{"physicalLocation": {"artifactLocation": {"uri": "go.mod"}}}]},
	  {"level": "none", "message": {"text": ""},
	    "descriptor": {"id": "go/diagnostics/successfully-extracted-files"},
	    "locations": [{"physicalLocation": {"artifactLocation": {"uri": "a.go"}}}]},
	  {"level": "none", "message": {"text": ""},
	    "descriptor": {"id": "go/baseline/expected-extracted-files"},
	    "locations": [{"physicalLocation": {"artifactLocation": {"uri": "a_test.go"}}}]},
	  {"level": "note", "message": {"text": "2 files were found"}},
	  {"message": {"text": "it is slow"}}`
	// flaw is a result, and leftOut are notifications of two extractions that failed, one
	// twice.
	flaw = `{"ruleId": "go/r", "message": {"text": "m (a).\nm (b)."},
	  "locations": [{"physicalLocation": {
	    "artifactLocation": {"uri": "a.go"}, "region": {"startLine": 7}}}]}`
	leftOut = `, {"level": "error", "message": {"text": "Extraction failed in c.go:\n\tno c"}},
	  {"level": "error", "message": {"text": "Extraction failed in b.go"}},
	  {"level": "error", "message": {"text": "Extraction failed in b.go"}}`
)

// logOf returns a SARIF log of one run with notifications and results.
func logOf(notifications, results string) string {
	return `{"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "CodeQL"}},
	  "invocations": [{"executionSuccessful": true,
	    "toolExecutionNotifications": [` + notifications + `]}], "results": [` + results + `]}]}`
}

// TestJudge checks that a scan ends as CodeQL's log says, with the files it read, and that
// one which left code out could not run and names that, once each, with what it found in the
// rest.
func TestJudge(t *testing.T) {
	both := []string{"go.mod", "a.go"}

	for name, c := range map[string]struct {
		log  string
		want outcome.Outcome
		read []string
		says string
	}{
		"nothing found": {log: logOf(noted, ""), want: outcome.Clean, read: both},
		"a flaw": {
			log: logOf(noted, flaw), want: outcome.Findings, read: both, says: "go/r",
		},
		"nothing read": {log: logOf("", ""), want: outcome.CouldNotRun, says: "it examined nothing"},
		"a part left out": {
			log: logOf(noted+leftOut, ""), want: outcome.CouldNotRun, read: both,
			says: "part of the code:\nExtraction failed in b.go\nExtraction failed in c.go: no c",
		},
		"no run": {
			log: `{"version": "2.1.0", "runs": []}`, want: outcome.CouldNotRun, says: "holds 0 runs",
		},
	} {
		t.Run(name, func(t *testing.T) {
			run := outcome.NewRun("CodeQL", "v1")
			if err := judge(run, c.log); err != nil {
				outcome.Failed(run, err)
			}

			err := outcome.Err(run)
			if got := outcome.Of(run); got != c.want || (err == nil) != (c.want == outcome.Clean) {
				t.Errorf("judge ended %q, %v; want %q", got, err, c.want)
			}

			if err != nil && !strings.Contains(err.Error(), c.says) {
				t.Errorf("judge says %q; want %q", err, c.says)
			}

			if got := examined(run); !slices.Equal(got, c.read) {
				t.Errorf("judge examined %q; want %q", got, c.read)
			}
		})
	}
}

// TestJudgePart checks that a scan which left code out still says what it found in the rest,
// where it did, and that a result with no location counts.
func TestJudgePart(t *testing.T) {
	const want = "Extraction failed in c.go: no c\nIn the rest it found:\n" +
		"a.go: go/r: m (a). m (b).\n?: go/s: n"

	err := judge(outcome.NewRun("CodeQL", "v1"), logOf(noted+leftOut,
		flaw+`, {"ruleId": "go/s", "message": {"text": "n"}}`))
	if !errors.Is(err, errPart) || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("judge: %v; want errPart, ending %q", err, want)
	}
}

// examined returns the files that run examined.
func examined(run *sarif.Run) []string {
	files := make([]string, 0, len(run.Artifacts))

	for _, a := range run.Artifacts {
		files = append(files, *a.Location.URI)
	}

	return files
}
