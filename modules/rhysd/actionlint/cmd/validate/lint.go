// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/actionlint-validate/internal/dagger/clients/actionlint"
)

// problemsFound is the status actionlint exits with when it found a problem, as
// https://github.com/rhysd/actionlint/blob/main/docs/usage.md#exit-status
// documents: any other but 0 is a run that failed.
const problemsFound = 1

// problem is one problem actionlint found, as its -format template is given it:
// https://github.com/rhysd/actionlint/blob/main/docs/usage.md#format-error-messages
type problem struct {
	Message string `json:"message"`
	Path    string `json:"filepath"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Kind    string `json:"kind"`
}

// examine runs actionlint on the workflow and fills run with the workflow, which
// it was given, the other files of its source, which it may read, and each
// problem it found, and returns why it could not run, if it could not.
func (w *Workflow) examine(
	ctx context.Context, lint *actionlint.Actionlint, run *sarif.Run,
) error {
	files, err := w.Source.Glob(ctx, "**/*")
	if err != nil {
		return fmt.Errorf("list the workflow's files: %w", err)
	}

	// Any status but 0 is an error here, since Dagger caches a run it accepts.
	report, err := lint.Ctr().WithExec([]string{"-format", "{{json .}}", w.Path},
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

	outcome.Given(run, outcome.KindFile, w.Path)

	return judge(run, code, report, stderr, files)
}

// judge fills run from one actionlint run, which exited with code, printed
// report, its problems as JSON, and stderr, over files, and returns why it could
// not run, if it could not. actionlint exits problemsFound when it reports a
// problem, so 0 with none is clean, problemsFound with some is findings, and
// anything else could not run: any other status, a status that disagrees with
// the report, and a report that does not read.
func judge(run *sarif.Run, code int, report, stderr string, files []string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	for _, f := range files {
		// Glob gives a directory a trailing slash.
		if !strings.HasSuffix(f, "/") {
			run.AddDistinctArtifact(f)
		}
	}

	if code != 0 && code != problemsFound {
		return fmt.Errorf("actionlint exited %d: %s", code, strings.TrimSpace(stderr))
	}

	var problems []problem
	if err := json.Unmarshal([]byte(report), &problems); err != nil {
		return fmt.Errorf("read actionlint's JSON: %w: %s", err, strings.TrimSpace(stderr))
	}

	switch {
	case problems == nil:
		return errors.New("actionlint's JSON is null, not a list of problems")
	case code == problemsFound && len(problems) == 0:
		return fmt.Errorf("actionlint exited %d with no problem", code)
	case code == 0 && len(problems) > 0:
		return fmt.Errorf("actionlint exited 0 with %d problems", len(problems))
	}

	run.Results = make([]*sarif.Result, 0, len(problems))
	for _, p := range problems {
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
