// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"path"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// What a report betterleaks finished says of itself.
const (
	// reportSchema is the version of the report's form that this module reads.
	reportSchema = "1"
	// scanComplete is the state of a scan that read all it set out to.
	scanComplete = "complete"
)

// report is what this module reads of betterleaks's JSON report.
type report struct {
	Schema   string     `json:"schema_version"`
	Findings []*finding `json:"findings"`
	Scan     *struct {
		State    string `json:"state"`
		Findings int    `json:"num_findings"`
	} `json:"scan"`
}

// finding is what this module reads of one finding: neither the secret nor the text
// around it, which betterleaks redacts too.
type finding struct {
	Rule        string            `json:"rule_id"`
	Description string            `json:"description"`
	Attributes  map[string]string `json:"attributes"`
	// Analysis is what the secret's provider said of it, absent when it was not asked.
	Analysis json.RawMessage `json:"analysis"`
	Location struct {
		Path  string `json:"path"`
		Start int    `json:"start_line"`
		End   int    `json:"end_line"`
	} `json:"location"`
}

// commitAttribute is the attribute that names the commit a finding is in.
const commitAttribute = "git.sha"

// results returns the findings of contents, betterleaks's JSON report, as the results
// of a receipt: none when it found none. It fails for a report of another form, of a
// scan that did not finish, or that holds another number of findings than it counts,
// since what betterleaks found is then not known. It fails too for a finding whose
// provider was asked about the secret, which no scan here may do.
func results(contents string) ([]*sarif.Result, error) {
	var r report
	if err := json.Unmarshal([]byte(contents), &r); err != nil {
		return nil, fmt.Errorf("read betterleaks's report: %w", err)
	}

	switch {
	case r.Schema != reportSchema:
		return nil, fmt.Errorf("betterleaks's report has the schema version %q, not %q",
			r.Schema, reportSchema)
	case r.Scan == nil || r.Scan.State != scanComplete:
		return nil, fmt.Errorf("betterleaks's report does not say that its scan is %s", scanComplete)
	case r.Scan.Findings != len(r.Findings):
		return nil, fmt.Errorf("betterleaks's report holds %d findings and counts %d",
			len(r.Findings), r.Scan.Findings)
	}

	found := make([]*sarif.Result, 0, len(r.Findings))

	for i, f := range r.Findings {
		if f == nil || f.Rule == "" {
			return nil, fmt.Errorf("finding %d of betterleaks's report names no rule", i)
		}

		if len(f.Analysis) > 0 {
			return nil, fmt.Errorf("betterleaks asked a provider about the secret of finding %d, "+
				"by the rule %s: revoke it", i, f.Rule)
		}

		found = append(found, f.result())
	}

	return found, nil
}

// judged returns what betterleaks found when it exited with code and printed stdout and
// stderr: nothing when code is 0, and the findings of its report when it is
// findingsExitCode. Any other status could not run, with stderr as the reason, and so could
// one that its report does not agree with.
func judged(code int, stdout, stderr string) ([]*sarif.Result, error) {
	if code != 0 && code != findingsExitCode {
		return nil, fmt.Errorf("betterleaks exited %d: %s", code, stderr)
	}

	found, err := results(stdout)
	if err != nil {
		return nil, err
	}

	if (code == findingsExitCode) != (len(found) > 0) {
		return nil, fmt.Errorf("betterleaks exited %d with %d findings", code, len(found))
	}

	return found, nil
}

// result returns f as a result of a receipt, at its file and lines, with the commit it
// is in, if any, in its message. The file is named from the workspace's root, where
// betterleaks puts ./ before it.
func (f *finding) result() *sarif.Result {
	message := f.Description
	if commit := f.Attributes[commitAttribute]; commit != "" {
		message += " In commit " + commit + "."
	}

	location := sarif.NewPhysicalLocation().
		WithArtifactLocation(sarif.NewSimpleArtifactLocation(path.Clean(f.Location.Path)))
	if f.Location.Start > 0 {
		location = location.WithRegion(sarif.NewRegion().
			WithStartLine(f.Location.Start).WithEndLine(max(f.Location.Start, f.Location.End)))
	}

	return sarif.NewRuleResult(f.Rule).
		WithMessage(sarif.NewTextMessage(message)).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(location)})
}
