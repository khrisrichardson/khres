// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package control runs a check on planted inputs and judges whether it ended on
// each as it must.
//
// A check that passes may have found nothing wrong, or may be unable to find
// anything: its tool's format changed, its rule matches nothing, or its error
// path passes. So each check that reports findings has three controls, a planted
// input each: one it must report, one it must pass, and one it cannot judge,
// which must end could not run and never clean. A module runs its own checks'
// controls in a check of its own, so whoever uses the module can run them too.
//
// It rests on the outcome package.
package control

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The rules of what Judge finds.
const (
	// RuleMisjudged is a check that did not end as a control says it must.
	RuleMisjudged = "control-misjudged"
	// RuleMissing is a check with no control of one of the three outcomes.
	RuleMissing = "control-missing"
)

// Control is a check's run on one planted input, and how it must end.
type Control struct {
	// Check is the DAG link of the check, as dag://#Shfmt.format.
	Check string
	// Input says what is planted.
	Input string
	// Want is how the check must end.
	Want outcome.Outcome
	// At is the planted input the check's receipt must name, as a file's path: one
	// it found something in, or, when it must end clean, one it examined, since a
	// check that read something else would be clean too. A control that must end could
	// not run needs none.
	At string
	// Says is what the check must say of the planted input, so that it fails for the
	// reason planted and no other: the rule of what it finds, or text of why it
	// could not run. A control that must end clean has none.
	Says string
	// Run runs the check on the planted input and returns its error, which must be nil
	// only when the check ended clean. The check keeps a receipt with outcome.Record.
	Run func(context.Context) error
}

// Check runs controls as the check called name does, records its receipt and
// returns its error. version is that of the tool the controlled checks run, and err
// why it could not be read, if it could not.
func Check(ctx context.Context, name, version string, err error, controls ...Control) error {
	run := outcome.NewRun(name, version)

	if err == nil {
		err = Judge(ctx, run, controls...)
	}

	if err != nil {
		outcome.Failed(run, err)
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// Judge runs each of controls and fills run, the receipt of the check that runs
// them, with each check controlled and with a result for each that did not end
// as it must, or that lacks a control of one of the outcomes. The checks leave no
// receipts of their own, since what they find is planted.
//
// It returns an error, and judges nothing, when a control is not whole.
func Judge(ctx context.Context, run *sarif.Run, controls ...Control) error {
	if err := whole(controls); err != nil {
		return err
	}

	run.Results = []*sarif.Result{}
	wanted := map[string]map[outcome.Outcome]bool{}

	var order []string

	for i := range controls {
		c := &controls[i]
		if wanted[c.Check] == nil {
			wanted[c.Check] = map[outcome.Outcome]bool{}
			order = append(order, c.Check)
		}

		wanted[c.Check][c.Want] = true

		if wrong := c.misjudged(ctx); wrong != "" {
			run.Results = append(run.Results, result(c.Check, RuleMisjudged, wrong))
		}
	}

	for _, check := range order {
		outcome.Reported(run, outcome.KindDaggerFunction, check)

		for _, o := range []outcome.Outcome{outcome.Findings, outcome.Clean, outcome.CouldNotRun} {
			if !wanted[check][o] {
				run.Results = append(run.Results, result(check, RuleMissing,
					fmt.Sprintf("no control has it end %q", o)))
			}
		}
	}

	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// whole returns an error for each of controls that could not show what it is for.
func whole(controls []Control) error {
	var errs []error

	for i := range controls {
		c := &controls[i]

		switch {
		case c.Check == "" || c.Input == "" || c.Run == nil:
			errs = append(errs, fmt.Errorf("control %d needs a check, an input and a run", i))
		case (c.Want == outcome.Clean) != (c.Says == ""):
			errs = append(errs, fmt.Errorf("%s on %s: a control that ends %q says %q",
				c.Check, c.Input, c.Want, c.Says))
		case c.Want != outcome.CouldNotRun && c.At == "":
			errs = append(errs, fmt.Errorf("%s on %s: a control that ends %q names no input",
				c.Check, c.Input, c.Want))
		}
	}

	return errors.Join(errs...)
}

// misjudged runs the check and returns how it did not end as it must, or "" when it
// did.
func (c *Control) misjudged(ctx context.Context) string {
	var run *sarif.Run

	err := c.Run(outcome.Capture(ctx, func(kept *sarif.Run) { run = kept }))

	// With no receipt the check stopped before it judged, which its error says.
	if run == nil && err == nil {
		return "on " + c.Input + " it passed and kept no receipt"
	}

	ended := outcome.Of(run)

	// Whoever runs the check sees its error, not its receipt.
	switch {
	case err == nil && ended != outcome.Clean:
		return fmt.Sprintf("on %s it ended %q and returned no error, so it passes", c.Input, ended)
	case err != nil && ended == outcome.Clean:
		return fmt.Sprintf("on %s it ended %q and returned an error saying %q", c.Input, ended, err)
	}

	if ended == c.Want && c.said(run, err) {
		return ""
	}

	got := fmt.Sprintf("%q", ended)
	if err != nil {
		got += fmt.Sprintf(" saying %q", err)
	}

	want := fmt.Sprintf("%q", c.Want)
	if c.At != "" {
		want += " at " + c.At
	}

	if c.Says != "" {
		want += fmt.Sprintf(" saying %q", c.Says)
	}

	return fmt.Sprintf("on %s it ended %s, and must end %s", c.Input, got, want)
}

// said returns whether run, and err with it, says of the planted input what the
// control plants there.
func (c *Control) said(run *sarif.Run, err error) bool {
	switch c.Want {
	case outcome.CouldNotRun:
		return err != nil && strings.Contains(err.Error(), c.Says)
	case outcome.Clean:
		return slices.ContainsFunc(run.Artifacts, func(a *sarif.Artifact) bool {
			return at(a.Location) == c.At
		})
	case outcome.Findings:
		return slices.ContainsFunc(run.Results, func(r *sarif.Result) bool {
			return r.RuleID != nil && *r.RuleID == c.Says &&
				slices.ContainsFunc(r.Locations, func(l *sarif.Location) bool {
					return l.PhysicalLocation != nil &&
						at(l.PhysicalLocation.ArtifactLocation) == c.At
				})
		})
	default:
		return false
	}
}

// at returns the URI of location, or "" when it has none.
func at(location *sarif.ArtifactLocation) string {
	if location == nil || location.URI == nil {
		return ""
	}

	return *location.URI
}

// result returns a result of rule about check that says message.
func result(check, rule, message string) *sarif.Result {
	return sarif.NewRuleResult(rule).
		WithMessage(sarif.NewTextMessage(message)).
		AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
			WithArtifactLocation(sarif.NewSimpleArtifactLocation(check))))
}
