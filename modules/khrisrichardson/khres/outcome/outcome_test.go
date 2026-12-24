// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// clean is the receipt of a clean run, which each test changes one part of.
func clean() *sarif.Run {
	run := NewRun("golangci-lint", "2.15.0")
	run.Invocations[0].WithExecutionSuccessful(true).WithExitCode(0)
	run.Results = []*sarif.Result{}
	Reported(run, KindFile, "pkg/a.go", "pkg/b.go")

	return run
}

// planted is a result the tool must report.
func planted() *sarif.Result {
	return sarif.NewRuleResult("nilerr").
		WithMessage(sarif.NewTextMessage("error is not nil but it returns nil")).
		AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
			WithArtifactLocation(sarif.NewSimpleArtifactLocation("pkg/a.go")).
			WithRegion(sarif.NewRegion().WithStartLine(12))))
}

// checkLog checks that encoded, what the error of the case name carries, is a
// valid SARIF log, whose one invocation's executionSuccessful alone tells
// findings from could not run.
func checkLog(t *testing.T, name string, encoded []byte, want Outcome) {
	t.Helper()

	log, err := sarif.FromBytes(encoded)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	if err = log.Validate(); err != nil {
		t.Errorf("%s: the value is not a SARIF log: %v\n%s", name, err, encoded)
	}

	// Read strictly, results that are null stay so.
	log, err = sarif.FromBytes(encoded, sarif.WithStrictValidation())
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	if len(log.Runs) != 1 || only(log.Runs[0]) == nil {
		t.Fatalf("%s: the log has not one run of one invocation: %s", name, encoded)
	}

	successful := only(log.Runs[0]).ExecutionSuccessful
	if successful == nil || *successful != (want == Findings) {
		t.Errorf("%s: the log does not say %s: %s", name, want, encoded)
	}

	if Of(log.Runs[0]) != want {
		t.Errorf("%s: the log's run is %s, want %s", name, Of(log.Runs[0]), want)
	}
}

func TestOutcome(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*sarif.Run) *sarif.Run
		want   Outcome
	}{
		"clean": {change: func(r *sarif.Run) *sarif.Run { return r }, want: Clean},
		"planted result": {
			change: func(r *sarif.Run) *sarif.Run { return r.AddResult(planted()) },
			want:   Findings,
		},
		"planted result with no location": {
			change: func(r *sarif.Run) *sarif.Run {
				return r.AddResult(sarif.NewRuleResult("x").
					WithMessage(sarif.NewTextMessage("a finding")))
			},
			want: Findings,
		},
		"no tool version": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Tool.Driver.Version = nil

				return r
			},
			want: CouldNotRun,
		},
		"no tool name": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Tool.Driver.WithName(" ")

				return r
			},
			want: CouldNotRun,
		},
		"no tool": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Tool = nil

				return r
			},
			want: CouldNotRun,
		},
		"no invocation": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Invocations = nil

				return r
			},
			want: CouldNotRun,
		},
		"two invocations": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Invocations = append(r.Invocations, r.Invocations[0])

				return r
			},
			want: CouldNotRun,
		},
		"execution unstated": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Invocations[0].ExecutionSuccessful = nil

				return r
			},
			want: CouldNotRun,
		},
		"not executed": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Invocations[0].WithExecutionSuccessful(false)

				return r
			},
			want: CouldNotRun,
		},
		"not executed with results": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Invocations[0].WithExecutionSuccessful(false)

				return r.AddResult(planted())
			},
			want: CouldNotRun,
		},
		"failed after its results": {
			change: func(r *sarif.Run) *sarif.Run {
				r.AddResult(planted())
				Failed(r, errors.New("the output does not parse"))

				return r
			},
			want: CouldNotRun,
		},
		"examined nothing": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Artifacts = nil

				return r
			},
			want: CouldNotRun,
		},
		"results undetermined": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Results = nil

				return r
			},
			want: CouldNotRun,
		},
		"a new run, executed": {
			change: func(*sarif.Run) *sarif.Run {
				r := NewRun("golangci-lint", "2.15.0")
				r.Invocations[0].WithExecutionSuccessful(true)
				r.AddDistinctArtifact("pkg/a.go")

				return r
			},
			want: CouldNotRun,
		},
		"every input only given": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Artifacts = nil
				Given(r, KindFile, "pkg/a.go")

				return r
			},
			want: Clean,
		},
		"every input only in reach": {
			change: func(r *sarif.Run) *sarif.Run {
				r.Artifacts = nil
				r.AddDistinctArtifact("pkg/a.go")

				return r
			},
			want: Clean,
		},
		"unparsed findings": {
			change: func(r *sarif.Run) *sarif.Run {
				Unparsed(r, "pkg/a.go:12: a finding\n  12 | the line\n     ^~~")

				return r
			},
			want: Findings,
		},
		"unparsed findings with nothing printed": {
			change: func(r *sarif.Run) *sarif.Run {
				Unparsed(r, "")

				return r
			},
			want: Findings,
		},
		"unparsed findings that failed": {
			change: func(r *sarif.Run) *sarif.Run {
				Unparsed(r, "pkg/a.go:12: a finding")
				Failed(r, errors.New("exec failed"))

				return r
			},
			want: CouldNotRun,
		},
		"no receipt": {
			change: func(*sarif.Run) *sarif.Run { return nil },
			want:   CouldNotRun,
		},
		"zero value": {
			change: func(*sarif.Run) *sarif.Run { return &sarif.Run{} },
			want:   CouldNotRun,
		},
	} {
		run := test.change(clean())

		if got := Of(run); got != test.want {
			t.Errorf("%s: Of() = %s, want %s", name, got, test.want)
		}

		err := Err(run)
		if (err == nil) != (test.want == Clean) {
			t.Errorf("%s: Err() = %v, want nil only for clean", name, err)
		}

		if err != nil && !strings.Contains(err.Error(), ": "+test.want.String()+":") {
			t.Errorf("%s: Err() = %q, which does not name %s", name, err, test.want)
		}

		if err != nil {
			checkLog(t, name, carriedLog(t, err), test.want)
		}

		if Small(run).ExecutionSuccessful != (test.want != CouldNotRun) {
			t.Errorf("%s: Small() = %+v, want it to say %s", name, Small(run), test.want)
		}
	}
}

func TestErrSaysWhy(t *testing.T) {
	for name, test := range map[string]struct {
		run  func() *sarif.Run
		want string
	}{
		"findings": {
			run: func() *sarif.Run { return clean().AddResult(planted()) },
			want: "golangci-lint 2.15.0: findings: 1 results\n" +
				"pkg/a.go:12: nilerr: error is not nil but it returns nil",
		},
		"examined nothing": {
			run: func() *sarif.Run {
				r := clean()
				r.Artifacts = nil

				return r
			},
			want: "golangci-lint 2.15.0: could not run: it examined nothing",
		},
		"failed": {
			run: func() *sarif.Run {
				r := clean()
				r.Invocations[0].WithExitCode(127)
				Failed(r, errors.New("sh: golangci-lint: not found"))

				return r
			},
			want: "golangci-lint 2.15.0: could not run: the tool did not execute successfully: " +
				"it exited 127: sh: golangci-lint: not found",
		},
		"zero value": {
			run:  func() *sarif.Run { return &sarif.Run{} },
			want: "unnamed tool: could not run: the tool is unnamed",
		},
		"unparsed": {
			run: func() *sarif.Run {
				r := clean()
				Unparsed(r, "pkg/a.go:12: a finding\n  12 | the line")

				return r
			},
			want: "golangci-lint 2.15.0: findings: results unknown, output unparsed: 2 lines\n" +
				"pkg/a.go:12: a finding\n  12 | the line",
		},
		"undetermined": {
			run: func() *sarif.Run {
				r := clean()
				r.Results = nil

				return r
			},
			want: "golangci-lint 2.15.0: could not run: it did not determine its results",
		},
	} {
		if err := Err(test.run()); err == nil || err.Error() != test.want {
			t.Errorf("%s: Err() = %v, want %q", name, err, test.want)
		}
	}
}

func TestOutcomeString(t *testing.T) {
	for outcome, want := range map[Outcome]string{
		CouldNotRun: "could not run",
		Findings:    "findings",
		Clean:       "clean",
		Outcome(7):  "Outcome(7)",
	} {
		if got := outcome.String(); got != want {
			t.Errorf("Outcome(%d).String() = %q, want %q", int(outcome), got, want)
		}
	}
}

// A SARIF run another tool wrote, as it is, is judged the same way.
func TestSARIFRun(t *testing.T) {
	const log = `{
		"tool": {"driver": {"name": "gosec", "version": "2.22.0"}},
		"invocations": [{"executionSuccessful": true, "exitCode": 1}],
		"artifacts": [{"location": {"uri": "main.go"}}],
		"results": [{
			"ruleId": "G101",
			"message": {"text": "Potential hardcoded credentials"},
			"locations": [{"physicalLocation": {
				"artifactLocation": {"uri": "main.go"},
				"region": {"startLine": 7}
			}}]
		}]
	}`

	var run sarif.Run
	if err := json.Unmarshal([]byte(log), &run); err != nil {
		t.Fatal(err)
	}

	want := "gosec 2.22.0: findings: 1 results\n" +
		"main.go:7: G101: Potential hardcoded credentials"
	if err := Err(&run); err == nil || err.Error() != want {
		t.Errorf("Err() = %v, want %q", err, want)
	}
}

func TestRelease(t *testing.T) {
	for pinned, want := range map[string]string{
		"1.7.12-r14": "1.7.12",
		"v0.12.0":    "0.12.0",
		"3.10.2":     "3.10.2",
		"v2.0.0-rc1": "2.0.0-rc1",
		"1.2-r0":     "1.2",
	} {
		if got := Release(pinned); got != want {
			t.Errorf("Release(%q) = %q, want %q", pinned, got, want)
		}
	}
}

// A run whose tool's version could not be read says why, and one that executed
// all the same says only that it has none.
func TestErrVersionUnread(t *testing.T) {
	run := NewRun("t", "")
	Failed(run, errors.New("pull the image: timeout"))

	if err := Err(run); err == nil ||
		!strings.HasSuffix(err.Error(), "the tool has no version: pull the image: timeout") {
		t.Errorf("Err = %v, want why the version could not be read", err)
	}

	run.Invocations[0].WithExecutionSuccessful(true)

	if err := Err(run); err == nil || !strings.HasSuffix(err.Error(), "the tool has no version") {
		t.Errorf("Err = %v, want only that there is no version", err)
	}

	run.Invocations = nil
	if err := Err(run); err == nil || !strings.HasSuffix(err.Error(), "the tool has no version") {
		t.Errorf("Err with no invocation = %v, want only that there is no version", err)
	}
}

// An unprobed version is noted, and changes no outcome.
func TestUnprobed(t *testing.T) {
	run := clean()
	Unprobed(run)

	if Of(run) != Clean || !strings.Contains(Small(run).Outcome, "clean") {
		t.Errorf("an unprobed clean run is %s", Of(run))
	}

	if notes := Small(run).Notes; !slices.Equal(notes, []string{unprobedID}) {
		t.Errorf("Small().Notes = %v, want [%s]", notes, unprobedID)
	}

	notes := run.Invocations[0].ToolExecutionNotifications
	if len(notes) != 1 || text(notes[0].Descriptor.ID) != unprobedID {
		t.Errorf("notifications = %+v, want one %s", notes, unprobedID)
	}
}
