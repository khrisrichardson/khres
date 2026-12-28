// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/koalaman/shellcheck/pkg/directive"

	"dagger/actionlint-validate/internal/dagger/clients/actionlint"
	"dagger/actionlint-validate/internal/dagger/clients/shellcheck"
)

// suppressionsProperty is the property of a run that holds how many directives
// of the file silence ShellCheck.
const suppressionsProperty = "suppressions"

// shellcheckKind is the kind of a problem ShellCheck found in a run: step.
const shellcheckKind = "shellcheck"

// directiveWorkflow is a workflow with a directive ShellCheck reads, on whose Probe it
// must comment. Without that, actionlint ran no ShellCheck, or says what it
// found in a way this does not read, and would seem to read no directive at all.
const directiveWorkflow = `on: push
jobs:
  control:
    runs-on: ubuntu-latest
    steps:
      - run: |
          # shellcheck disable=SC2086
          :
`

// Suppressions fails when a ShellCheck directive has no rule, no reason or nothing to hide.
//
// A directive that silences ShellCheck in a run: step, # shellcheck disable=,
// must name each rule it silences, not all of them or a range, say why after a #
// on its own line, and silence a finding actionlint would otherwise report. One
// that silences nothing hides the next problem at its place.
//
// ShellCheck itself says which lines are directives, as actionlint runs it, so a
// comment of the workflow's own is none, and what each hides: actionlint checks
// the workflow again without each rule a directive names, and that rule must
// then find more. The workspace's actionlint.yaml governs that, so a finding it
// ignores is not hidden here, nor is one of a rule actionlint turns off.
//
// A temporary directive says so in its reason, by any of pending:, owner: and
// exp:, and must say all three, as in pending: #123 owner:name exp:2027-03-01.
// It fails after that date, in UTC. The check cannot tell that a reason with none
// of them is of a temporary one. As the date passes with no change to a file, the
// check runs again each day.
//
// Its receipt examines the workflow and finds each fault at its line, and its
// suppressions property is how many directives there are. A workflow with none
// passes. One with a directive in a quoted or folded script, which has no line
// of its own, could not run.
// +check
// +cache="24h"
func (w *Workflow) Suppressions(ctx context.Context) error {
	return receipt(ctx, w.Path, w.present, (*examined).suppressions)
}

// Suppressions fails when a ShellCheck directive has no rule, no reason or nothing to hide.
//
// It holds the directives of the action's run: steps to what a workflow's are
// held to, in the workflow Lint gives actionlint, and finds each fault at its
// line of the action's file.
// +check
// +cache="24h"
func (c *CompositeAction) Suppressions(ctx context.Context) error {
	return receipt(ctx, c.Path, c.present, (*examined).suppressions)
}

// suppressions fills run with the file at name and what is wrong with each
// directive that silences ShellCheck in it, and returns why it could not run, if
// it could not.
func (e *examined) suppressions(ctx context.Context, name string, run *sarif.Run) error {
	contents, err := e.source.File(e.path).Contents(ctx)
	if err != nil {
		return fmt.Errorf("read %s: %w", e.path, err)
	}

	found, err := directives(ctx, contents)
	if err != nil {
		return err
	}

	faults, err := e.faults(ctx, contents, found)
	if err != nil {
		return err
	}

	outcome.Given(run, outcome.KindFile, name)
	outcome.Property(run, suppressionsProperty, len(found))

	run.Results = make([]*sarif.Result, len(faults))
	for i, f := range faults {
		at := problem{Path: e.path, Line: f.Line, Column: 1}
		if e.place != nil {
			at = e.place(at)
		}

		run.Results[i] = sarif.NewRuleResult(f.Rule).
			WithMessage(sarif.NewTextMessage(f.Message)).
			AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(at.Path)).
				WithRegion(sarif.NewRegion().WithStartLine(at.Line))))
	}

	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// directives returns the directives of contents, a workflow, that silence
// ShellCheck.
func directives(ctx context.Context, contents string) ([]directive.Directive, error) {
	probe := directive.Probe(contents)
	if probe == contents {
		return nil, nil
	}

	written := directive.Written(contents)
	probes := append([]string{directive.Probe(directiveWorkflow), contents, probe},
		directive.Probes(contents, written)...)

	// In no repository, so no actionlint.yaml hides what ShellCheck says of them.
	ctr := shellcheck.New().Install(actionlint.New().Ctr())
	names := make([]string, len(probes))

	for i, p := range probes {
		names[i] = strconv.Itoa(i) + ".yaml"
		ctr = ctr.WithNewFile("/probes/"+names[i], p)
	}

	comments, err := commentsOn(ctx, ctr.WithWorkdir("/probes"), names...)
	if err != nil {
		return nil, err
	}

	return read(written, comments, names)
}

// read returns those of written that ShellCheck reads as directives, by
// comments, its comments on the files names: the control, the workflow as
// written, its Probe, and its Probes in the order of written.
func read(
	written []directive.Directive, comments []directive.Comment, names []string,
) ([]directive.Directive, error) {
	unknown := map[string]int{}

	for _, c := range comments {
		if c.Code == directive.UnknownKeyCode {
			unknown[c.File]++
		}
	}

	planted, asWritten, probe, probes := names[0], names[1], names[2], names[3:]
	if unknown[planted] == 0 {
		return nil, errors.New("actionlint reports nothing of ShellCheck's on a directive " +
			"planted for it, so it cannot tell which lines are directives")
	}

	// Each directive ShellCheck reads accounts for the comments its probe lacks.
	left := unknown[probe] - unknown[asWritten]
	for _, p := range probes {
		left -= unknown[probe] - unknown[p]
	}

	if left != 0 {
		return nil, errors.New("a ShellCheck directive is in a quoted or folded script, " +
			"which has no line of its own: write the script as a literal block, run: |")
	}

	return directive.ReadAmong(written, comments, probe, probes), nil
}

// faults returns each fault of found, the directives of contents, the workflow.
func (e *examined) faults(
	ctx context.Context, contents string, found []directive.Directive,
) ([]directive.Fault, error) {
	var out []directive.Fault

	for _, d := range found {
		out = append(out, d.Faults(time.Now())...)
	}

	trials := directive.Trials(contents, found)
	if len(trials) == 0 {
		return out, nil
	}

	comments, err := e.commentsOf(ctx, e.path, contents)
	if err != nil {
		return nil, err
	}

	tried := make([]string, len(trials))

	for i, t := range trials {
		tried[i] = directive.Beside(e.path, i)

		more, err := e.commentsOf(ctx, tried[i], t.Contents)
		if err != nil {
			return nil, err
		}

		comments = append(comments, more...)
	}

	return append(out, directive.Idle(comments, e.path, tried, trials)...), nil
}

// commentsOf returns ShellCheck's comments on contents in place of the workflow,
// each in the file name. It is checked at the workflow's own path, by which
// actionlint.yaml may say what to ignore.
func (e *examined) commentsOf(
	ctx context.Context, name, contents string,
) ([]directive.Comment, error) {
	in := *e
	in.source = e.source.WithNewFile(e.path, contents)

	comments, err := commentsOn(ctx, in.ctr(), e.path)
	for i := range comments {
		comments[i].File = name
	}

	return comments, err
}

// commentsOn returns ShellCheck's comments on the workflows at paths, which
// actionlint checks in ctr, however many there are.
func commentsOn(
	ctx context.Context, ctr *core.Container, paths ...string,
) ([]directive.Comment, error) {
	ran := ctr.WithExec(append([]string{"-format", jsonFormat}, paths...),
		core.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return nil, err
	}

	report, err := ran.Stdout(ctx)
	if err != nil {
		return nil, err
	}

	stderr, err := ran.Stderr(ctx)
	if err != nil {
		return nil, err
	}

	problems, err := parse(code, report, stderr)
	if err != nil {
		return nil, err
	}

	return commentsAmong(problems)
}

// ruleCode matches ShellCheck's code in the message of a problem it found, as in
// "shellcheck reported issue in this script: SC2086:info:1:6: ...".
var ruleCode = regexp.MustCompile(`\bSC(\d+):`)

// commentsAmong returns those of problems ShellCheck found, each in the file of
// its path's name. It fails on one that does not say which rule found it.
func commentsAmong(problems []problem) ([]directive.Comment, error) {
	var out []directive.Comment

	for _, p := range problems {
		if p.Kind != shellcheckKind {
			continue
		}

		m := ruleCode.FindStringSubmatch(p.Message)
		if m == nil {
			return nil, fmt.Errorf("actionlint names no rule of ShellCheck's: %s", p.Message)
		}

		code, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, fmt.Errorf("read the rule of %q: %w", p.Message, err)
		}

		out = append(out, directive.Comment{File: path.Base(p.Path), Line: p.Line, Code: code})
	}

	return out, nil
}
