// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/commitlint-validate/internal/dagger/clients/commitlint"
)

// The statuses commitlint exits with under --strict when it found something, as
// https://commitlint.js.org/reference/cli.html documents: warnings alone, and
// errors.
const (
	warningsExitCode = 2
	errorsExitCode   = 3
)

const (
	// noRules is the name commitlint gives the error it reports for a
	// configuration with no rules, which is not a rule a message breaks.
	noRules = "empty-rules"
	// formatterPath is where formatter is mounted.
	formatterPath = "/report.mjs"
)

// formatter prints commitlint's report as JSON.
//
//go:embed report.mjs
var formatter string

// report is what commitlint hands a formatter, which its @commitlint/types
// package declares as FormattableReport.
type report struct {
	Results []struct {
		Errors   []problem `json:"errors"`
		Warnings []problem `json:"warnings"`
	} `json:"results"`
}

// problem is a rule a message breaks, and how.
type problem struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

// lint runs commitlint, with src's configuration, on message, the message of
// the commit at uri, and fills run with that commit, which it was given, and
// each rule the message breaks, and returns why it could not run, if it could
// not.
func lint(
	ctx context.Context, src *core.Directory, run *sarif.Run, uri, message string,
) error {
	outcome.Given(run, outcome.KindGitCommits, uri)

	// Under --strict commitlint exits 2 or 3 for what it finds, and 1 only for a
	// failure of its own; without it, both exit 1. Any status but 0 is an error
	// here, since Dagger caches a run it accepts.
	printed, err := commitlint.New(commitlint.CommitlintOpts{Source: src}).Ctr().
		WithNewFile(formatterPath, formatter).
		WithExec([]string{"--strict", "--format", formatterPath},
			core.ContainerWithExecOpts{UseEntrypoint: true, Stdin: message}).
		Stdout(ctx)

	var (
		code   int
		stderr string
	)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		code, printed, stderr = exited.ExitCode, exited.Stdout, exited.Stderr
	} else if err != nil {
		return err
	}

	return judge(run, code, printed, stderr, uri)
}

// judge fills run from one commitlint run on the message of the commit at uri,
// which exited with code and printed its report as JSON, and stderr, and returns
// why it could not run, if it could not. commitlint exits errorsExitCode when it
// reports an error and warningsExitCode when it reports warnings alone, so 0
// with neither is clean, either status with what it says is findings, and
// anything else could not run: any other status, a status that disagrees with
// the report, a report that does not read or is not of one message, and a
// configuration with no rules.
func judge(run *sarif.Run, code int, printed, stderr, uri string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	if code != 0 && code != warningsExitCode && code != errorsExitCode {
		return fmt.Errorf("commitlint exited %d: %s", code, strings.TrimSpace(stderr))
	}

	var r report
	if err := json.Unmarshal([]byte(printed), &r); err != nil {
		return fmt.Errorf("read commitlint's report: %w: %s", err, strings.TrimSpace(stderr))
	}

	if len(r.Results) != 1 {
		return fmt.Errorf("commitlint reported on %d messages, not one", len(r.Results))
	}

	failures, warnings := r.Results[0].Errors, r.Results[0].Warnings

	switch {
	case failures == nil || warnings == nil:
		return errors.New("commitlint's report lacks its list of errors or of warnings")
	case len(failures) == 1 && failures[0].Name == noRules:
		return errors.New("the workspace's commitlint configuration has no rules to " +
			"check HEAD's message against")
	case code != status(len(failures), len(warnings)):
		return fmt.Errorf("commitlint exited %d with %d errors and %d warnings",
			code, len(failures), len(warnings))
	}

	run.Results = make([]*sarif.Result, 0, len(failures)+len(warnings))
	for _, p := range failures {
		run.Results = append(run.Results, result(p, "error", uri))
	}

	for _, p := range warnings {
		run.Results = append(run.Results, result(p, "warning", uri))
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}

// status returns the status commitlint exits with under --strict when it
// reports as many errors and warnings as failures and warnings say.
func status(failures, warnings int) int {
	switch {
	case failures > 0:
		return errorsExitCode
	case warnings > 0:
		return warningsExitCode
	default:
		return 0
	}
}

// result returns p as a result of level at the commit at uri: commitlint does
// not say where in the message a rule is broken.
func result(p problem, level, uri string) *sarif.Result {
	return sarif.NewRuleResult(p.Name).
		WithLevel(level).
		WithMessage(sarif.NewTextMessage(p.Message)).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(uri)))})
}
