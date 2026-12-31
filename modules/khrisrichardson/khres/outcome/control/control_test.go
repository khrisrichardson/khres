// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package control_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

const (
	check   = "dag://#Example.check"
	planted = "planted.txt"
	other   = "other.txt"
	broken  = "it does not parse"
	rule    = "planted-rule"
)

// ends returns a check that ends as want says, finding planted when that is findings.
func ends(want outcome.Outcome) func(context.Context) error {
	return func(ctx context.Context) error {
		run := outcome.NewRun("example", "v1.0.0")
		outcome.Reported(run, outcome.KindFile, planted)

		run.Results = []*sarif.Result{}
		run.Invocations[0].WithExecutionSuccessful(true)

		switch want {
		case outcome.Findings:
			run.Results = append(run.Results, sarif.NewRuleResult(rule).
				WithMessage(sarif.NewTextMessage("wrong")).
				AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(planted)))))
		case outcome.CouldNotRun:
			outcome.Failed(run, errors.New(broken))
		case outcome.Clean:
		}

		outcome.Record(ctx, run)

		return outcome.Err(run)
	}
}

// all returns the three controls of a check that ends as each says it must.
func all() []control.Control {
	return []control.Control{
		{check, "a fault", outcome.Findings, planted, rule, ends(outcome.Findings)},
		{check, "no fault", outcome.Clean, planted, "", ends(outcome.Clean)},
		{check, "a broken file", outcome.CouldNotRun, "", broken, ends(outcome.CouldNotRun)},
	}
}

// judged returns the rule and the message of each result of controls.
func judged(t *testing.T, controls []control.Control) []string {
	t.Helper()

	run := outcome.NewRun("controls", "v1.0.0")
	if err := control.Judge(t.Context(), run, controls...); err != nil {
		t.Fatal(err)
	}

	if len(run.Artifacts) != 1 {
		t.Errorf("examined %d checks, want 1", len(run.Artifacts))
	}

	out := make([]string, len(run.Results))
	for i, r := range run.Results {
		out[i] = *r.RuleID + ": " + *r.Message.Text
	}

	return out
}

// TestJudge checks that a check passes only when it ends each control as it must,
// for the reason planted.
func TestJudge(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		change func([]control.Control) []control.Control
		want   []string // text each result holds, in order
	}{
		{"as it must", func(c []control.Control) []control.Control { return c }, nil},
		{"passes a fault", func(c []control.Control) []control.Control {
			c[0].Run = ends(outcome.Clean)

			return c
		}, []string{`control-misjudged: on a fault it ended "clean", and must end "findings"`}},
		{"reports no fault", func(c []control.Control) []control.Control {
			c[1].Run = ends(outcome.Findings)

			return c
		}, []string{`control-misjudged: on no fault it ended "findings"`}},
		{"passes a broken file", func(c []control.Control) []control.Control {
			c[2].Run = ends(outcome.Clean)

			return c
		}, []string{`control-misjudged: on a broken file it ended "clean"`}},
		{"finds it elsewhere", func(c []control.Control) []control.Control {
			c[0].At = other

			return c
		}, []string{`and must end "findings" at other.txt saying "planted-rule"`}},
		{"finds something else", func(c []control.Control) []control.Control {
			c[0].Says = "other-rule"

			return c
		}, []string{`and must end "findings" at planted.txt saying "other-rule"`}},
		{"examined something else", func(c []control.Control) []control.Control {
			c[1].At = other

			return c
		}, []string{`on no fault it ended "clean", and must end "clean" at other.txt`}},
		{"could not run for another reason", func(c []control.Control) []control.Control {
			c[2].Says = "no such file"

			return c
		}, []string{`and must end "could not run" saying "no such file"`}},
		{"returned no error for what it found", func(c []control.Control) []control.Control {
			c[0].Run = func(ctx context.Context) error {
				_ = ends(outcome.Findings)(ctx)

				return nil
			}

			return c
		}, []string{`on a fault it ended "findings" and returned no error, so it passes`}},
		{"returned no error when it could not run", func(c []control.Control) []control.Control {
			c[2].Run = func(ctx context.Context) error {
				_ = ends(outcome.CouldNotRun)(ctx)

				return nil
			}

			return c
		}, []string{`on a broken file it ended "could not run" and returned no error, so it passes`}},
		{"returned an error though clean", func(c []control.Control) []control.Control {
			c[1].Run = func(ctx context.Context) error {
				return errors.Join(ends(outcome.Clean)(ctx), errors.New(broken))
			}

			return c
		}, []string{`on no fault it ended "clean" and returned an error saying "it does not parse"`}},
		{"kept no receipt", func(c []control.Control) []control.Control {
			c[1].Run = func(context.Context) error { return nil }

			return c
		}, []string{"on no fault it passed and kept no receipt"}},
		{"stopped before it judged", func(c []control.Control) []control.Control {
			c[0].Run = func(context.Context) error { return errors.New("no engine") }

			return c
		}, []string{`on a fault it ended "could not run" saying "no engine"`}},
		{
			"lacks one", func(c []control.Control) []control.Control { return c[:2] },
			[]string{`control-missing: no control has it end "could not run"`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := judged(t, tc.change(all()))
			if !slices.EqualFunc(got, tc.want, strings.Contains) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestJudgeRefuses checks that a control that could not show what it is for is
// refused, and no check runs.
func TestJudgeRefuses(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*control.Control){
		"no check":            func(c *control.Control) { c.Check = "" },
		"no input":            func(c *control.Control) { c.Input = "" },
		"no run":              func(c *control.Control) { c.Run = nil },
		"no place":            func(c *control.Control) { c.At = "" },
		"any finding":         func(c *control.Control) { c.Says = "" },
		"clean with an error": func(c *control.Control) { c.Want = outcome.Clean },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			controls := all()
			controls[1].Run = func(context.Context) error {
				t.Error("a check ran")

				return nil
			}
			change(&controls[0])

			run := outcome.NewRun("controls", "v1.0.0")
			if err := control.Judge(t.Context(), run, controls...); err == nil {
				t.Error("got no error")
			}
		})
	}
}

// TestCheck checks that the check of the controls ends as they do, and could not run
// when the version of their tool could not be read.
func TestCheck(t *testing.T) {
	t.Parallel()

	const (
		name    = "controls"
		version = "v1.0.0"
	)

	wrong := all()
	wrong[0].Run = ends(outcome.Clean)

	for _, tc := range []struct {
		name     string
		version  string
		err      error
		controls []control.Control
		want     outcome.Outcome
	}{
		{"as each must", version, nil, all(), outcome.Clean},
		{"one passes a fault", version, nil, wrong, outcome.Findings},
		{"no version", "", errors.New(broken), all(), outcome.CouldNotRun},
		{"none", version, nil, nil, outcome.CouldNotRun},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got outcome.Outcome

			ctx := outcome.Capture(t.Context(), func(run *sarif.Run) { got = outcome.Of(run) })
			err := control.Check(ctx, name, tc.version, tc.err, tc.controls...)

			if got != tc.want || (err == nil) != (tc.want == outcome.Clean) {
				t.Errorf("ended %q with %v, want %q", got, err, tc.want)
			}
		})
	}
}
