// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/suppression"
	"github.com/khrisrichardson/khres/modules/koalaman/shellcheck/pkg/directive"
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

func TestWritten(t *testing.T) {
	t.Parallel()

	want := []directive.Directive{
		{Line: 2, Rules: []string{quoting}, Reason: "one word each"},
		{Line: 4, Rules: []string{quoting, "SC2046"}},
		{Line: 6, Rules: []string{"2154"}, Reason: "set by the caller"},
		{Line: 8, Rules: []string{"all"}, Reason: "generated"},
	}
	if got := directive.Written(suppressed); !reflect.DeepEqual(got, want) {
		t.Errorf("Written = %+v; want %+v", got, want)
	}
}

// A directive that names one rule and says why has no fault as written; all of
// them, a range, and no reason are each one.
func TestFaults(t *testing.T) {
	t.Parallel()

	for written, want := range map[string][]string{
		"disable=SC2086 # why":             nil,
		"disable=SC2086":                   {directive.GivesNoReason},
		"disable=SC2086 #":                 {directive.GivesNoReason},
		"disable=all # why":                {directive.NamesNoRule},
		"disable=SC2086,SC1000-SC2000 # w": {directive.NamesNoRule},
		"disable=all": {
			directive.NamesNoRule, directive.GivesNoReason,
		},
		"disable=SC1 # owner:x exp:2027-03-01 pending:y": {suppression.Expired},
		"disable=SC1 # exp:2027-03-02":                   {suppression.PendingUnstated},
	} {
		var got []string

		for _, d := range directive.Written("# shellcheck " + written) {
			for _, f := range d.Faults(time.Date(2027, time.March, 2, 0, 0, 0, 0, time.UTC)) {
				got = append(got, f.Rule)

				if f.Line != 1 || f.Message == "" {
					t.Errorf("%q: %+v; want a message at line 1", written, f)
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
func TestTrials(t *testing.T) {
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

	got := directive.Trials(suppressed, directive.Written(suppressed))
	if len(got) != len(want) {
		t.Fatalf("Trials returned %d trials; want %d", len(got), len(want))
	}

	for i, w := range want {
		lines := strings.Split(suppressed, "\n")
		lines[w.line-1] = w.written

		if g := got[i]; g.Line != w.line || g.Code != w.code ||
			g.Contents != strings.Join(lines, "\n") {
			t.Errorf("trial %d = %+v; want SC%d out of line %d", i, g, w.code, w.line)
		}
	}
}

// A trial is beside its script and has its extension: ShellCheck reads a sourced
// file with no shebang in the shell its extension names.
func TestBeside(t *testing.T) {
	t.Parallel()

	for file, want := range map[string]string{
		"scripts/lib.bash":   "scripts/lib.1.bash",
		"scripts/lib.dash":   "scripts/lib.1.dash",
		"a.b/run":            "a.b/run.1",
		planted:              "planted.1.sh",
		"scripts/v1.2/x.ksh": "scripts/v1.2/x.1.ksh",
	} {
		if got := directive.Beside(file, 1); got != want {
			t.Errorf("Beside(%q) = %q; want %q", file, got, want)
		}
	}
}

// Only a comment on a key ShellCheck does not know, at its line, makes a line a
// directive.
func TestRead(t *testing.T) {
	t.Parallel()

	written := []directive.Directive{{Line: 2}, {Line: 4}, {Line: 6}}
	comments := []directive.Comment{
		{
			Line: 2, Code: directive.UnknownKeyCode,
		}, {Line: 3, Code: directive.UnknownKeyCode}, {Line: 4, Code: 2086},
	}

	want := []directive.Directive{{Line: 2}}
	if got := directive.Read(written, comments); !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v; want %+v", got, want)
	}
}

// Of the lines written as directives, ShellCheck reads as one each whose own
// probe has a comment fewer.
func TestReadAmong(t *testing.T) {
	t.Parallel()

	written := directive.Written(suppressed)[:2]
	comments := []directive.Comment{
		{File: planted, Code: directive.UnknownKeyCode},
		{File: planted, Code: directive.UnknownKeyCode},
		{File: "0", Code: directive.UnknownKeyCode},
		{File: "1", Code: directive.UnknownKeyCode},
		{File: "1", Code: directive.UnknownKeyCode},
	}

	got := directive.ReadAmong(written, comments, planted, []string{"0", "1"})
	if !reflect.DeepEqual(got, written[:1]) {
		t.Errorf("ReadAmong = %+v; want %+v", got, written[:1])
	}
}

// Each of Probes leaves its own directive, and only it, as written.
func TestProbes(t *testing.T) {
	t.Parallel()

	const contents = "# shellcheck disable=SC1\n:\n# shellcheck disable=SC2 # why\n:"

	want := []string{
		"# shellcheck disable=SC1\n:\n# shellcheck suppression=SC2 # why\n:",
		"# shellcheck suppression=SC1\n:\n# shellcheck disable=SC2 # why\n:",
	}
	if got := directive.Probes(contents, directive.Written(contents)); !reflect.DeepEqual(got, want) {
		t.Errorf("Probes = %q; want %q", got, want)
	}

	if got := directive.Probe(contents); strings.Contains(got, "disable") {
		t.Errorf("Probe = %q, which still silences a rule", got)
	}
}

// A directive left with no key keeps its indent, which the YAML around a
// workflow's script reads.
func TestTrialsKeepIndent(t *testing.T) {
	t.Parallel()

	const contents = "  - run: |\n      # shellcheck disable=SC2086 # why\n      echo $x"

	trials := directive.Trials(contents, directive.Written(contents))
	if want := "  - run: |\n      #\n      echo $x"; len(trials) != 1 || trials[0].Contents != want {
		t.Errorf("Trials = %+v; want one of %q", trials, want)
	}
}

// A rule hides something only when it has more findings without its directive
// than the file as written has left of it, in the trial's own file.
func TestIdle(t *testing.T) {
	t.Parallel()

	tried := []string{"0.sh", "1.sh", "2.sh"}
	trials := []directive.Trial{{Line: 1, Code: 2086}, {Line: 2, Code: 2086}, {Line: 3, Code: 2046}}
	comments := []directive.Comment{
		{File: planted, Code: 2086},
		{File: tried[0], Code: 2086},
		{File: tried[0], Code: 2086},
		{File: tried[1], Code: 2086},
		{File: tried[1], Code: 2046},
		{File: tried[2], Code: 2086},
	}

	lines := make([]int, 0, len(trials))

	for _, f := range directive.Idle(comments, planted, tried, trials) {
		if f.Rule != directive.HidesNothing {
			t.Errorf("fault %+v; want %s", f, directive.HidesNothing)
		}

		lines = append(lines, f.Line)
	}

	if want := []int{2, 3}; !reflect.DeepEqual(lines, want) {
		t.Errorf("Idle found lines %v; want %v", lines, want)
	}
}
