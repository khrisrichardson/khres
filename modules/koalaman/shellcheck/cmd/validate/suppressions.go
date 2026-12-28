// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/koalaman/shellcheck/pkg/directive"

	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
)

// suppressionsProperty is the property of a run that holds how many directives
// of the script silence ShellCheck.
const suppressionsProperty = "suppressions"

// Suppressions fails when a ShellCheck directive has no rule, no reason or nothing to hide.
//
// A directive that silences ShellCheck, # shellcheck disable=, must name each
// rule it silences, not all of them or a range, say why after a # on its own
// line, and silence a finding ShellCheck would otherwise have. One that silences
// nothing hides the next problem at its place.
//
// ShellCheck itself says which lines are directives, so one quoted in a
// here-document is none, and what each hides: it checks the script again
// without each rule a directive names, and that rule must then find more. The
// same .shellcheckrc governs both, so a rule turned off there is not hidden
// here. A directive hides nothing too when a wider one covers it: ShellCheck
// applies one above the script's first command to the whole script, and one
// above a pipeline or a loop to all of it.
//
// A temporary directive says so in its reason, by any of pending:, owner: and
// exp:, and must say all three, as in pending: #123 owner:name exp:2027-03-01.
// It fails after that date, in UTC. The check cannot tell that a reason with none
// of them is of a temporary one. As the date passes with no change to a file, the
// check runs again each day.
//
// Its receipt examines the script and finds each fault at its line, and its
// suppressions property is how many directives there are. A script with none
// passes. One shfmt does not take for a script could not run, and neither could one
// whose .shellcheckrc holds what ShellCheck does not know, as Lint could not.
// +check
// +cache="24h"
func (s *Script) Suppressions(ctx context.Context) error {
	version, err := shellcheck.New().Pinned(ctx)
	run := outcome.NewRun("shellcheck", version)

	if err == nil {
		err = s.examineSuppressions(ctx, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// examineSuppressions fills run with the script and what is wrong with each
// directive that silences ShellCheck in it, and returns why it could not run,
// if it could not.
func (s *Script) examineSuppressions(ctx context.Context, run *sarif.Run) error {
	files, err := s.taken(ctx)
	if err != nil {
		return err
	}

	outcome.Reported(run, outcome.KindFile, files...)

	run.Results = []*sarif.Result{}
	count := 0

	for _, file := range files {
		if configErr := configured(ctx, s.Source, file); configErr != nil {
			return configErr
		}

		contents, readErr := s.Source.File(file).Contents(ctx)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", file, readErr)
		}

		found, findErr := directives(ctx, file, contents)
		if findErr != nil {
			return findErr
		}

		count += len(found)

		faults, judgeErr := s.judgeDirectives(ctx, file, contents, found)
		if judgeErr != nil {
			return judgeErr
		}

		run.Results = append(run.Results, faults...)
	}

	outcome.Property(run, suppressionsProperty, count)
	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// directives returns the directives of contents, the script at file, that
// silence ShellCheck.
func directives(ctx context.Context, file, contents string) ([]directive.Directive, error) {
	written := directive.Written(contents)
	if len(written) == 0 {
		return nil, nil
	}

	probed := "/probe" + path.Ext(file)

	comments, err := commentsOn(ctx, shellcheck.New().Ctr().
		WithNewFile(probed, directive.Probe(contents)), "--norc", probed)
	if err != nil {
		return nil, err
	}

	return directive.Read(written, comments), nil
}

// judgeDirectives returns a result for each fault of found, the directives of
// contents, the script at file.
func (s *Script) judgeDirectives(
	ctx context.Context, file, contents string, found []directive.Directive,
) ([]*sarif.Result, error) {
	var faults []directive.Fault

	for _, d := range found {
		faults = append(faults, d.Faults(time.Now())...)
	}

	trials := directive.Trials(contents, found)
	if len(trials) > 0 {
		// Beside the script, so the same .shellcheckrc governs each.
		source, tried := s.Source, make([]string, len(trials))

		for i, t := range trials {
			tried[i] = directive.Beside(file, i)
			source = source.WithNewFile(tried[i], t.Contents)
		}

		comments, err := commentsOn(ctx,
			shellcheck.New(shellcheck.ShellcheckOpts{Source: source}).Ctr(),
			append([]string{file}, tried...)...)
		if err != nil {
			return nil, err
		}

		faults = append(faults, directive.Idle(comments, file, tried, trials)...)
	}

	results := make([]*sarif.Result, len(faults))
	for i, f := range faults {
		results[i] = sarif.NewRuleResult(f.Rule).
			WithMessage(sarif.NewTextMessage(f.Message)).
			AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(file)).
				WithRegion(sarif.NewRegion().WithStartLine(f.Line))))
	}

	return results, nil
}

// commentsOn returns ShellCheck's comments in ctr, run with args, however many
// there are.
func commentsOn(
	ctx context.Context, ctr *core.Container, args ...string,
) ([]directive.Comment, error) {
	ran := ctr.WithExec(append([]string{formatFlag}, args...),
		core.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return nil, err
	}

	if code != 0 && code != findingsExitCode {
		stderr, _ := ran.Stderr(ctx)

		return nil, fmt.Errorf("shellcheck exited %d: %s", code, stderr)
	}

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return nil, err
	}

	comments, err := parse(stdout)
	out := make([]directive.Comment, len(comments))

	for i, c := range comments {
		out[i] = directive.Comment{File: c.File, Line: c.Line, Code: c.Code}
	}

	return out, err
}
