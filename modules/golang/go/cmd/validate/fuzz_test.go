// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// fuzzRead is the name of the target the tests find, fuzz and list.
const fuzzRead = "FuzzRead"

// TestTargetsIn checks that each fuzz target go test would run is found, with the
// nearest module above it, and nothing that only looks like one.
func TestTargetsIn(t *testing.T) {
	const one = "package p\n\nimport \"testing\"\n\nfunc FuzzRead(f *testing.F) {}\n"

	source := tree.Files{
		"a/read_test.go": one + "\nfunc FuzzWrite(f *testing.F) {}\n" +
			"\nfunc TestRead(t *testing.T) {}\n",
		"a/pkg/read_test.go": one,
		"a/b/read_test.go":   one,
		"root_test.go":       one,
		// Not go test's to run: another parameter, a name that goes on in lower case,
		// one a string holds, and a file no module has as its own.
		"a/not_test.go": "package p\n\nfunc FuzzNot(f int) {}\n\nfunc Fuzzy(f *testing.F) {}\n\n" +
			"const source = `\nfunc FuzzText(f *testing.F) {}\n`\n",
		"a/testdata/read_test.go": one,
		"a/read.go":               one,
	}

	got, err := targetsIn(t.Context(), source, []string{".", "a", "a/b"})

	want := []target{
		{".", ".", fuzzRead},
		{"a", ".", fuzzRead},
		{"a", ".", "FuzzWrite"},
		{"a", "pkg", fuzzRead},
		{"a/b", ".", fuzzRead},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("targetsIn = %v, %v; want %v", got, err, want)
	}

	// A module that is not listed owns nothing here, and no target is no pass.
	if got, err := targetsIn(t.Context(), source, []string{"c"}); err == nil {
		t.Errorf("targetsIn = %v, want an error where there is no target", got)
	}
}

// TestTrialOf checks that what a target came to is go test's last word on it, and that
// a target that was never fuzzed was given no input.
func TestTrialOf(t *testing.T) {
	const (
		baseline = `{"Action":"output","Test":"FuzzRead","Output":` +
			`"fuzz: elapsed: 0s, gathering baseline coverage: 1/1 completed, ` +
			`now fuzzing with 4 workers\n"}` + "\n"
		early = `{"Action":"output","Test":"FuzzRead","Output":` +
			`"fuzz: elapsed: 3s, execs: 100 (33/sec), new interesting: 1 (total: 2)\n"}` + "\n"
		late = `{"Action":"output","Test":"FuzzRead","Output":` +
			`"fuzz: elapsed: 6s, execs: 250 (50/sec), new interesting: 4 (total: 5)\n"}` + "\n"
	)

	for name, tc := range map[string]struct {
		stream string
		want   trial
	}{
		"fuzzed":  {baseline + early + late, trial{elapsed: "6s", inputs: 250, reached: 4}},
		"skipped": {`{"Action":"skip","Test":"FuzzRead"}` + "\n", trial{}},
		"seeds":   {baseline, trial{}},
	} {
		if got, err := trialOf(tc.stream); err != nil || got != tc.want {
			t.Errorf("%s: trialOf = %+v, %v; want %+v", name, got, err, tc.want)
		}
	}

	if got, err := trialOf("FAIL\n"); err == nil {
		t.Errorf("trialOf = %+v, want an error for what is no event", got)
	}
}

// TestBlame checks which failures name an input: one go test wrote and one it was
// given, not one it ended with for another reason.
func TestBlame(t *testing.T) {
	const wrote = "FuzzRead:\n    --- FAIL: FuzzRead (0.00s)\n    \n" +
		"    Failing input written to testdata/fuzz/FuzzRead/81476e3145e0ed8c\n    To re-run:\n"

	if got := written.FindStringSubmatch(wrote); len(got) != 2 ||
		got[1] != "testdata/fuzz/FuzzRead/81476e3145e0ed8c" {
		t.Errorf("written finds %q in %q", got, wrote)
	}

	const seed = "FuzzRead:\nfailure while testing seed corpus entry: FuzzRead/seed#0\n"
	if !given.MatchString(seed) || written.MatchString(seed) {
		t.Errorf("a failing seed is not told from an input go test wrote: %q", seed)
	}

	const ended = "FuzzRead:\n    context deadline exceeded\n"
	if given.MatchString(ended) || written.MatchString(ended) {
		t.Errorf("a run that ended early blames an input: %q", ended)
	}
}

// TestTable checks the table's rows.
func TestTable(t *testing.T) {
	got := table([]trial{
		{target: target{"a", "pkg", fuzzRead}, elapsed: "30s", inputs: 9, reached: 2},
	})

	const want = "| Target | Fuzzed for | Inputs | Reached new code |\n| :-- | --: | --: | --: |\n" +
		"| `a/pkg.FuzzRead` | 30s | 9 | 2 |\n"
	if got != want {
		t.Errorf("table = %q, want %q", got, want)
	}
}
