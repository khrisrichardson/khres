// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// git and helm are the main packages of two KRM functions' images.
	git  = "tools/git/cmd/transform"
	helm = "tools/helm/cmd/transform"
	// fixable is a vulnerability with a fix the tests' fixtures find.
	fixable = "CVE-2026-0001-zlib"
)

// sarifOf returns a SARIF report of one grype run whose results are results.
func sarifOf(results ...string) string {
	return `{"version":"2.1.0","$schema":"https://json.schemastore.org/sarif-2.1.0.json",` +
		`"runs":[{"tool":{"driver":{"name":"grype"}},"results":[` +
		strings.Join(results, ",") + `]}]}`
}

// vulnerability returns a grype SARIF result for id at level, located at a
// path inside the image, as grype locates one.
func vulnerability(id, level string) string {
	return `{"ruleId":"` + id + `","level":"` + level + `","message":{"text":"` + id + `"},` +
		`"locations":[{"physicalLocation":{"artifactLocation":{"uri":"/lib/apk/db/installed"}}}]}`
}

// A run is clean when grype exits 0 over some image and finds nothing; any
// result, whatever its level, is findings; and every other ending could not
// run.
func TestJudge(t *testing.T) {
	clean := imageScan{image: git, report: sarifOf()}

	for _, c := range []struct {
		name  string
		scans []imageScan
		want  outcome.Outcome
	}{
		{"clean", []imageScan{clean}, outcome.Clean},
		{"two clean images", []imageScan{clean, {image: helm, report: sarifOf()}}, outcome.Clean},
		{
			"a fix at error",
			[]imageScan{{image: git, report: sarifOf(vulnerability(fixable, "error"))}},
			outcome.Findings,
		},
		{
			"a fix at note",
			[]imageScan{{image: git, report: sarifOf(vulnerability(fixable, "note"))}},
			outcome.Findings,
		},
		{"a failure", []imageScan{{image: git, code: 1, report: sarifOf()}}, outcome.CouldNotRun},
		{
			"a failure after a clean image",
			[]imageScan{clean, {image: helm, code: 1, report: sarifOf()}},
			outcome.CouldNotRun,
		},
		{"unreadable report", []imageScan{{image: git, report: "not sarif"}}, outcome.CouldNotRun},
		{
			"no run in the report",
			[]imageScan{{image: git, report: `{"version":"2.1.0","runs":[]}`}},
			outcome.CouldNotRun,
		},
		{"no image", nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("grype", "0.104.0")
			if err := judge(run, c.scans); err != nil {
				outcome.Failed(run, err)
			}

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}
		})
	}
}

// Each result keeps grype's own location and names, as its analysis target,
// the image it was found in; each image is an artifact.
func TestJudgeNamesTheImage(t *testing.T) {
	run := outcome.NewRun("grype", "0.104.0")

	scans := []imageScan{
		{image: git, report: sarifOf()},
		{image: helm, report: sarifOf(vulnerability(fixable, "warning"))},
	}
	if err := judge(run, scans); err != nil {
		t.Fatal(err)
	}

	if len(run.Artifacts) != 2 {
		t.Errorf("artifacts = %d, want both images", len(run.Artifacts))
	}

	if len(run.Results) != 1 {
		t.Fatalf("results = %d, want one", len(run.Results))
	}

	r := run.Results[0]
	if r.AnalysisTarget == nil || *r.AnalysisTarget.URI != helm {
		t.Errorf("analysis target = %v, want %s", r.AnalysisTarget, helm)
	}

	if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != "/lib/apk/db/installed" {
		t.Errorf("location = %s, want grype's own", uri)
	}
}
