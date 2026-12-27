// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

const (
	// leastFound and mostFound bound the statuses zizmor exits with when it found
	// something, one for each severity:
	// https://docs.zizmor.sh/usage/#exit-codes. Any other but 0 is a run that failed.
	leastFound = 11
	mostFound  = 14
)

// primary is the kind of the location that a finding is about. The others only
// explain it.
const primary = "Primary"

// finding is one finding of zizmor's JSON report, version 1:
// https://docs.zizmor.sh/usage/#json.
type finding struct {
	Audit       string     `json:"ident"`
	Description string     `json:"desc"`
	URL         string     `json:"url"`
	Locations   []location `json:"locations"`
}

// location is one place a finding names.
type location struct {
	Symbolic struct {
		Key struct {
			Local struct {
				Path string `json:"verbatim_path"`
			} `json:"Local"`
		} `json:"key"`
		Annotation string `json:"annotation"`
		Kind       string `json:"kind"`
	} `json:"symbolic"`
	Concrete struct {
		Location struct {
			// Start counts rows and columns from 0.
			Start struct {
				Row    int `json:"row"`
				Column int `json:"column"`
			} `json:"start_point"`
		} `json:"location"`
	} `json:"concrete"`
}

// judge fills run from one zizmor run, which exited with code and printed report,
// its findings as JSON, and stderr, and returns why it could not run, if it could
// not.
func judge(run *sarif.Run, code int, report, stderr string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	findings, err := parse(code, report, stderr)
	if err != nil {
		return err
	}

	results := make([]*sarif.Result, len(findings))
	for i := range findings {
		if results[i], err = findings[i].result(); err != nil {
			return err
		}
	}

	run.Results = results

	invocation.WithExecutionSuccessful(true)

	return nil
}

// parse returns the findings of report, which zizmor printed as JSON, with stderr,
// before it exited with code. It leaves out those a comment or the configuration
// accepts. 0 with none is clean and a status of a severity with some is findings.
// Anything else could not run: any other status, a status that disagrees with the
// report, and a report that does not read.
func parse(code int, report, stderr string) ([]finding, error) {
	stderr = strings.TrimSpace(stderr)
	found := code >= leastFound && code <= mostFound

	if code != 0 && !found {
		return nil, fmt.Errorf("zizmor exited %d: %s", code, stderr)
	}

	var findings []finding
	if err := json.Unmarshal([]byte(report), &findings); err != nil {
		return nil, fmt.Errorf("read zizmor's JSON: %w: %s", err, stderr)
	}

	if findings == nil {
		return nil, errors.New("zizmor's JSON is null, not a list of findings")
	}

	if found != (len(findings) > 0) {
		return nil, fmt.Errorf("zizmor exited %d with %d findings", code, len(findings))
	}

	return findings, nil
}

// result returns f as a result of a receipt, at the place it is about.
func (f *finding) result() (*sarif.Result, error) {
	for i := range f.Locations {
		at := &f.Locations[i]
		if at.Symbolic.Kind != primary {
			continue
		}

		path := at.Symbolic.Key.Local.Path
		if path == "" {
			break
		}

		message := fmt.Sprintf("%s: %s (%s)", f.Description, at.Symbolic.Annotation, f.URL)
		start := at.Concrete.Location.Start

		return sarif.NewRuleResult(f.Audit).
			WithMessage(sarif.NewTextMessage(message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(
						sarif.NewSimpleArtifactLocation(strings.TrimPrefix(path, "./"))).
					WithRegion(sarif.NewRegion().
						WithStartLine(start.Row + 1).WithStartColumn(start.Column + 1)))}), nil
	}

	return nil, fmt.Errorf("zizmor's finding %q names no file it is about", f.Audit)
}
