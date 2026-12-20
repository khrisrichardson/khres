// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// clean is the receipt of a clean run, which each test changes one part of.
func clean() *sarif.Run {
	run := NewRun("golangci-lint", "2.15.0")
	run.Invocations[0].WithExecutionSuccessful(true).WithExitCode(0)
	run.AddDistinctArtifact("pkg/a.go")
	run.AddDistinctArtifact("pkg/b.go")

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
				return r.AddResult(sarif.NewRuleResult("x"))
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
