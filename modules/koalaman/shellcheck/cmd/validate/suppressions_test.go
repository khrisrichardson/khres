// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"strings"
	"testing"
)

const (
	// quoting is a rule a script silences, and planted the script.
	quoting = "SC2086"
	planted = "planted.sh"
)

// suppressed is a script with a directive of each form ShellCheck reads, and
// lines that only look like one.
const suppressed = `#!/bin/sh
# shellcheck disable=SC2086 # one word each
echo $1
# shellcheck disable=SC2086,SC2046
echo $1 $(ls)
#shellcheck source=/dev/null disable=2154 # set by the caller
. "$x"
# shellcheck disable=all # generated
# shellcheck shell=sh
# see shellcheck disable=SC1
echo "disable=SC2"
`

func TestCandidates(t *testing.T) {
	t.Parallel()

	want := []directive{
		{line: 2, rules: []string{quoting}, reason: "one word each"},
		{line: 4, rules: []string{quoting, "SC2046"}},
		{line: 6, rules: []string{"2154"}, reason: "set by the caller"},
		{line: 8, rules: []string{"all"}, reason: "generated"},
	}
	if got := candidates(suppressed); !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %+v; want %+v", got, want)
	}
}

// A directive that names one rule and says why has no fault as written; all of
// them, a range, and no reason are each one.
func TestFaults(t *testing.T) {
	t.Parallel()

	for written, want := range map[string][]string{
		"disable=SC2086 # why":             nil,
		"disable=SC2086":                   {ruleGivesNoReason},
		"disable=SC2086 #":                 {ruleGivesNoReason},
		"disable=all # why":                {ruleNamesNoRule},
		"disable=SC2086,SC1000-SC2000 # w": {ruleNamesNoRule},
		"disable=all":                      {ruleNamesNoRule, ruleGivesNoReason},
	} {
		var got []string

		for _, d := range candidates("# shellcheck " + written) {
			for _, r := range d.faults(planted) {
				got = append(got, *r.RuleID)

				if line := *r.Locations[0].PhysicalLocation.Region.StartLine; line != 1 {
					t.Errorf("%q: a fault at line %d; want 1", written, line)
				}
			}
		}

		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: faults %q; want %q", written, got, want)
		}
	}
}

// Each trial takes one rule out of one directive, and leaves every other line,
// rule and key as it is.
func TestTrialsOf(t *testing.T) {
	t.Parallel()

	want := []struct {
		line, code int
		written    string
	}{
		{2, 2086, "#"},
		{4, 2086, "# shellcheck disable=SC2046"},
		{4, 2046, "# shellcheck disable=SC2086"},
		{6, 2154, "#shellcheck source=/dev/null"},
	}

	got := trialsOf(suppressed, candidates(suppressed))
	if len(got) != len(want) {
		t.Fatalf("trialsOf returned %d trials; want %d", len(got), len(want))
	}

	for i, w := range want {
		lines := strings.Split(suppressed, "\n")
		lines[w.line-1] = w.written

		if g := got[i]; g.line != w.line || g.code != w.code ||
			g.contents != strings.Join(lines, "\n") {
			t.Errorf("trial %d = %+v; want SC%d out of line %d", i, g, w.code, w.line)
		}
	}
}

// A trial is beside its script and has its extension: ShellCheck reads a sourced
// file with no shebang in the shell its extension names.
func TestTrialPath(t *testing.T) {
	t.Parallel()

	for file, want := range map[string]string{
		"scripts/lib.bash":   "scripts/lib.1.bash",
		"scripts/lib.dash":   "scripts/lib.1.dash",
		"a.b/run":            "a.b/run.1",
		planted:              "planted.1.sh",
		"scripts/v1.2/x.ksh": "scripts/v1.2/x.1.ksh",
	} {
		if got := trialPath(file, 1); got != want {
			t.Errorf("trialPath(%q) = %q; want %q", file, got, want)
		}
	}
}

// Only a comment on a key ShellCheck does not know, at its line, makes a line a
// directive.
func TestReadAsDirectives(t *testing.T) {
	t.Parallel()

	written := []directive{{line: 2}, {line: 4}, {line: 6}}
	comments := []comment{
		{Line: 2, Code: unknownKeyCode}, {Line: 3, Code: unknownKeyCode}, {Line: 4, Code: 2086},
	}

	want := []directive{{line: 2}}
	if got := readAsDirectives(written, comments); !reflect.DeepEqual(got, want) {
		t.Errorf("readAsDirectives = %+v; want %+v", got, want)
	}
}

// A rule hides something only when it finds more without its directive than
// the script as written has left of it, in the trial's own file.
func TestHidingNothing(t *testing.T) {
	t.Parallel()

	files := []string{planted, "0.sh", "1.sh", "2.sh"}
	trials := []trial{{line: 1, code: 2086}, {line: 2, code: 2086}, {line: 3, code: 2046}}
	comments := []comment{
		{File: planted, Code: 2086},
		{File: files[1], Code: 2086},
		{File: files[1], Code: 2086},
		{File: files[2], Code: 2086},
		{File: files[2], Code: 2046},
		{File: files[3], Code: 2086},
	}

	got := hidingNothing(comments, files, trials)

	lines := make([]int, 0, len(got))
	for _, r := range got {
		where := r.Locations[0].PhysicalLocation
		if *r.RuleID != ruleHidesNothing || *where.ArtifactLocation.URI != planted {
			t.Errorf("result %s at %s", *r.RuleID, *where.ArtifactLocation.URI)
		}

		lines = append(lines, *where.Region.StartLine)
	}

	if want := []int{2, 3}; !reflect.DeepEqual(lines, want) {
		t.Errorf("hidingNothing found lines %v; want %v", lines, want)
	}
}
