// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// A reader that says more or less than it must is a result at its package, and
// one that says exactly that is none.
func TestMisread(t *testing.T) {
	want := []string{plantedReached}

	for name, c := range map[string]struct {
		got  []string
		want int
	}{
		"read":               {want, 0},
		"nothing found":      {nil, 1},
		"the unreached, too": {[]string{plantedReached, plantedUnreached}, 1},
	} {
		found := misread([]reading{{reader: jsonReader, format: "JSON", got: c.got, want: want}})
		if len(found) != c.want {
			t.Errorf("%s: misread = %+v, want %d", name, found, c.want)
		}

		for _, f := range found {
			if f.uri != jsonReader || f.rule != rulePlantedMisread {
				t.Errorf("%s: result = %+v", name, f)
			}
		}
	}
}

// Each planted advisory says that it is one, and is of the symbol given.
func TestPlantedAdvisory(t *testing.T) {
	advisory, err := plantedAdvisory(plantedReached, "Getwd", "1.9999.0")
	if err != nil {
		t.Fatal(err)
	}

	var read struct {
		ID      string `json:"id"`
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(advisory), &read); err != nil {
		t.Fatal(err)
	}

	if read.ID != plantedReached || read.Summary != plantedSummary ||
		!strings.Contains(advisory, `"symbols":["Getwd"]`) {
		t.Errorf("advisory = %s", advisory)
	}

	unnamed, unnamedErr := plantedAdvisory(plantedUnnamed, "", "1.9999.0")
	if unnamedErr != nil || !strings.Contains(unnamed, `"ecosystem_specific":{}`) {
		t.Errorf("advisory = %s, %v, want one that names no package", unnamed, unnamedErr)
	}
}

// A scan that could not run is an error, and not a reader that found nothing.
func TestReachedBySARIF(t *testing.T) {
	report := sarifOf(
		vulnerability(plantedReached, "error"), vulnerability(plantedUnreached, "warning"))

	run := outcome.NewRun("govulncheck", "v1.10.0")
	if err := judge(run, 0, report, "", []string{"example.com/planted"}); err != nil {
		t.Fatal(err)
	}

	if got, err := reachedBySARIF(run); err != nil || !slices.Equal(got, []string{plantedReached}) {
		t.Errorf("reachedBySARIF = %q, %v; want %s", got, err, plantedReached)
	}

	failed := outcome.NewRun("govulncheck", "v1.10.0")
	outcome.Failed(failed, errors.New("no such container"))

	if got, err := reachedBySARIF(failed); err == nil {
		t.Errorf("reachedBySARIF of a scan that could not run = %q", got)
	}
}

// Each statement is read with the product vex names in it.
func TestStatements(t *testing.T) {
	const doc = `{"@context":"https://openvex.dev/ns/v0.2.0","@id":"govulncheck/vex:1",` +
		`"author":"Unknown Author","timestamp":"2026-12-26T00:00:00Z","version":1,"statements":[` +
		`{"vulnerability":{"name":"` + plantedUnreached + `"},"products":[{"@id":"Unknown Product"}],` +
		`"status":"not_affected","justification":"vulnerable_code_not_present"},` +
		`{"vulnerability":{"name":"` + plantedReached + `"},"products":[{"@id":"Unknown Product"}],` +
		`"status":"affected"}]}`

	got, err := statements([]byte(doc))

	want := []string{
		plantedReached + " pkg:generic/planted affected",
		plantedUnreached + " pkg:generic/planted not_affected",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("statements = %q, %v; want %q", got, err, want)
	}
}
