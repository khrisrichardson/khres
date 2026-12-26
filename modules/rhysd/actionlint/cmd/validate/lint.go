// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/actionlint-validate/internal/dagger"
	"dagger/actionlint-validate/internal/dagger/clients/actionlint"
	"dagger/actionlint-validate/internal/dagger/clients/shellcheck"
)

// problemsFound is the status actionlint exits with when it found a problem, as
// https://github.com/rhysd/actionlint/blob/main/docs/usage.md#exit-status
// documents: any other but 0 is a run that failed.
const problemsFound = 1

// jsonFormat is the -format template that prints the problems as JSON.
const jsonFormat = "{{json .}}"

// problem is one problem actionlint found, as its -format template is given it:
// https://github.com/rhysd/actionlint/blob/main/docs/usage.md#format-error-messages
type problem struct {
	Message string `json:"message"`
	Path    string `json:"filepath"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Kind    string `json:"kind"`
}

// examined is what one run of actionlint examines.
type examined struct {
	// source holds the workflow and what actionlint reads for it.
	source *dagger.Directory
	// path is the workflow's path in source.
	path string
	// place says where in the workspace a problem of the workflow is. Nil when
	// the workflow is a file of the workspace, where the problem already is.
	place func(problem) problem
}

// receipt judges the file of the workspace at path by examine, on what present
// returns for it, and records the receipt. It fails when examine finds a problem
// or cannot run.
func receipt(
	ctx context.Context, path string,
	present func(context.Context) (*examined, error),
	examine func(*examined, context.Context, string, *sarif.Run) error,
) error {
	version, err := actionlint.New().Pinned(ctx)
	run := outcome.NewRun("actionlint", version)

	var e *examined

	if err == nil {
		e, err = present(ctx)
	}

	if err == nil {
		err = examine(e, ctx, path, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// ctr returns a container that runs actionlint in the source, with the ShellCheck
// it checks a run: step's shell with.
func (e *examined) ctr() *core.Container {
	lint := actionlint.New(actionlint.ActionlintOpts{Source: e.source.WithNewFile(gitFile, "")})

	return shellcheck.New().Install(lint.Ctr())
}

// examine runs actionlint on the workflow and fills run with the file at path,
// which it was given, the other files of its source, which it may read, and
// each problem it found, and returns why it could not run, if it could not.
func (e *examined) examine(ctx context.Context, path string, run *sarif.Run) error {
	files, err := e.source.Glob(ctx, "**/*")
	if err != nil {
		return fmt.Errorf("list the files actionlint reads: %w", err)
	}

	// Any status but 0 is an error here, since Dagger caches a run it accepts.
	report, err := e.ctr().WithExec([]string{"-format", jsonFormat, e.path},
		core.ContainerWithExecOpts{UseEntrypoint: true}).Stdout(ctx)

	var (
		code   int
		stderr string
	)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		code, report, stderr = exited.ExitCode, exited.Stdout, exited.Stderr
	} else if err != nil {
		return err
	}

	outcome.Given(run, outcome.KindFile, path)

	if e.place != nil {
		// The workflow is made for this run, and no file of the workspace.
		files = slices.DeleteFunc(files, func(f string) bool { return f == e.path })
	}

	return judge(run, code, report, stderr, files, e.place)
}

// judge fills run from one actionlint run, which exited with code, printed
// report, its problems as JSON, and stderr, over files, and returns why it could
// not run, if it could not. place, unless it is nil, says where in the workspace
// a problem is.
func judge(
	run *sarif.Run, code int, report, stderr string, files []string, place func(problem) problem,
) error {
	invocation := run.Invocations[0].WithExitCode(code)

	for _, f := range files {
		// Glob gives a directory a trailing slash.
		if !strings.HasSuffix(f, "/") {
			run.AddDistinctArtifact(f)
		}
	}

	problems, err := parse(code, report, stderr)
	if err != nil {
		return err
	}

	run.Results = make([]*sarif.Result, 0, len(problems))
	for _, p := range problems {
		if place != nil {
			p = place(p)
		}

		run.Results = append(run.Results, sarif.NewRuleResult(p.Kind).
			WithMessage(sarif.NewTextMessage(p.Message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(p.Path)).
					WithRegion(sarif.NewRegion().WithStartLine(p.Line).WithStartColumn(p.Column)))}))
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}

// parse returns the problems of report, which actionlint printed as JSON, with
// stderr, before it exited with code. It exits problemsFound when it reports a
// problem, so 0 with none is clean, problemsFound with some is findings, and
// anything else could not run: any other status, a status that disagrees with
// the report, and a report that does not read.
func parse(code int, report, stderr string) ([]problem, error) {
	if code != 0 && code != problemsFound {
		return nil, fmt.Errorf("actionlint exited %d: %s", code, strings.TrimSpace(stderr))
	}

	var problems []problem
	if err := json.Unmarshal([]byte(report), &problems); err != nil {
		return nil, fmt.Errorf("read actionlint's JSON: %w: %s", err, strings.TrimSpace(stderr))
	}

	switch {
	case problems == nil:
		return nil, errors.New("actionlint's JSON is null, not a list of problems")
	case code == problemsFound && len(problems) == 0:
		return nil, fmt.Errorf("actionlint exited %d with no problem", code)
	case code == 0 && len(problems) > 0:
		return nil, fmt.Errorf("actionlint exited 0 with %d problems", len(problems))
	}

	return problems, nil
}
