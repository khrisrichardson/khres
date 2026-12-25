// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// git is the main package of a KRM function's image.
	git = "tools/git/cmd/transform"
	// fixable is a vulnerability with a fix the tests' fixtures find.
	fixable = "CVE-2026-0001-zlib"
	// built is when the database of databased was built.
	built = "2026-12-23T06:20:21Z"
	// databased is grype's JSON of a run, as far as it names the database.
	databased = `{"descriptor":{"db":{"status":{"schemaVersion":"v6.1.11",` +
		`"from":"manual import","built":"` + built + `","path":"/grype-db/6/vulnerability.db"}}}}`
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

// A run is clean when grype exits 0 and finds nothing; any result, whatever its
// level, is findings; and every other ending could not run.
func TestJudge(t *testing.T) {
	for _, c := range []struct {
		name string
		scan imageScan
		want outcome.Outcome
	}{
		{"clean", imageScan{document: databased, report: sarifOf()}, outcome.Clean},
		{
			"a fix at error",
			imageScan{document: databased, report: sarifOf(vulnerability(fixable, "error"))},
			outcome.Findings,
		},
		{
			"a fix at note",
			imageScan{document: databased, report: sarifOf(vulnerability(fixable, "note"))},
			outcome.Findings,
		},
		{"a failure", imageScan{code: 1, document: databased, report: sarifOf()}, outcome.CouldNotRun},
		{
			"no database named",
			imageScan{document: `{"descriptor":{}}`, report: sarifOf()},
			outcome.CouldNotRun,
		},
		{"unreadable document", imageScan{report: sarifOf()}, outcome.CouldNotRun},
		{"unreadable report", imageScan{document: databased, report: "not sarif"}, outcome.CouldNotRun},
		{
			"no run in the report",
			imageScan{document: databased, report: `{"version":"2.1.0","runs":[]}`},
			outcome.CouldNotRun,
		},
		{
			"a run with no results",
			imageScan{document: databased, report: `{"version":"2.1.0","runs":[{}]}`},
			outcome.CouldNotRun,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.scan.image = git

			run := outcome.NewRun("grype", "0.104.0")
			if err := judge(run, &c.scan); err != nil {
				outcome.Failed(run, err)
			}

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}
		})
	}
}

// A result keeps grype's own location and names, as its analysis target, the
// image it was found in, which is the artifact examined.
func TestJudgeNamesTheImage(t *testing.T) {
	run := outcome.NewRun("grype", "0.104.0")

	scan := imageScan{
		image: git, document: databased, report: sarifOf(vulnerability(fixable, "warning")),
	}
	if err := judge(run, &scan); err != nil {
		t.Fatal(err)
	}

	if len(run.Artifacts) != 1 || *run.Artifacts[0].Location.URI != git {
		t.Errorf("artifacts = %v, want %s alone", run.Artifacts, git)
	}

	if len(run.Results) != 1 {
		t.Fatalf("results = %d, want one", len(run.Results))
	}

	r := run.Results[0]
	if r.AnalysisTarget == nil || *r.AnalysisTarget.URI != git {
		t.Errorf("analysis target = %v, want %s", r.AnalysisTarget, git)
	}

	if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != "/lib/apk/db/installed" {
		t.Errorf("location = %s, want grype's own", uri)
	}
}

// The receipt's driver names the database: when it was built, where it is from,
// and the digest of the archive the caller gave.
func TestStateDatabase(t *testing.T) {
	const digest = "sha256:f5ff66784f60"

	for _, given := range []string{"", digest} {
		run := outcome.NewRun("grype", "0.104.0")
		if err := stateDatabase(run, &imageScan{document: databased, digest: given}); err != nil {
			t.Fatal(err)
		}

		got, ok := run.Tool.Driver.Properties.Properties["db"].(map[string]any)
		if !ok {
			t.Fatalf("driver's properties = %v, want db", run.Tool.Driver.Properties)
		}

		if got["built"] != built || got["from"] != "manual import" {
			t.Errorf("db = %v, want when it was built and where it is from", got)
		}

		if stated, _ := got["digest"].(string); stated != given {
			t.Errorf("digest = %q, want %q", stated, given)
		}
	}
}

// A database is taken only with a digest, which decides what is scanned with.
func TestArchive(t *testing.T) {
	const at = "https://example.com/v6/vulnerability-db.tar.zst"

	digest := "sha256:" + strings.Repeat("0f", 32)

	url, got, err := archive(at + "?checksum=" + digest)
	if err != nil || url != at || got != digest {
		t.Errorf("archive = %q, %q, %v, want %q and %q", url, got, err, at, digest)
	}

	for _, unpinned := range []string{at, at + "?checksum=", at + "?checksum=sha256:0f"} {
		if _, _, err := archive(unpinned); !errors.Is(err, errUnpinned) {
			t.Errorf("archive(%q) = %v, want %v", unpinned, err, errUnpinned)
		}
	}
}

// A pass notes each vulnerability a statement left out, and what grype left out for
// another reason it does not.
func TestJudgeNotesStatements(t *testing.T) {
	const left = `{"vulnerability":{"id":"GHSA-1"},` +
		`"artifact":{"purl":"pkg:golang/golang.org/x/text@v0.3.5"},"appliedIgnoreRules":[`

	run := outcome.NewRun("grype", "0.104.0")
	scan := imageScan{image: git, report: sarifOf(), document: strings.TrimSuffix(databased, "}") +
		`,"ignoredMatches":[` +
		left + `{"namespace":"vex","vex-status":"not_affected"}]},` +
		left + `{"namespace":"","fix-state":"unknown"}]}]}`}

	if err := judge(run, &scan); err != nil {
		t.Fatal(err)
	}

	small := outcome.Small(run)
	if small.Outcome != outcome.Clean.String() || len(small.Notes) != 1 ||
		small.Notes[0] != statementApplied ||
		small.NoteTexts[0] != "GHSA-1 in pkg:golang/golang.org/x/text@v0.3.5: "+
			"govulncheck states not_affected" {
		t.Errorf("the receipt is %s, want it clean, with one note", small)
	}
}
