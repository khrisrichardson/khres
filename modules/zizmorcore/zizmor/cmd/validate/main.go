// Package main is a Dagger module that audits the workspace's GitHub Actions
// workflows, composite actions and Dependabot configuration with zizmor.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/zizmor-validate/internal/dagger"
	"dagger/zizmor-validate/internal/dagger/clients/zizmor"
)

// ZizmorValidate audits the workspace's use of GitHub Actions with zizmor.
type ZizmorValidate struct{}

// configurations are the files zizmor reads its configuration from.
var configurations = []string{".github/zizmor.y*ml", "zizmor.y*ml"}

// auditFiles is what the audit reads: the files zizmor audits, as it finds them
// itself in a directory, and its configuration. Each is a glob, since a workspace
// need have none of them, and either extension will do.
var auditFiles = declaration.Files{
	Inputs: append([]string{
		".github/workflows/*.y*ml", "**/action.y*ml", ".github/dependabot.y*ml",
	}, configurations...),
}

// Audit fails when zizmor finds a security problem in the use of GitHub Actions.
//
// It fails too when zizmor could not run or could not read a file. zizmor audits
// every workflow, composite action and Dependabot configuration of the workspace:
// a trigger that runs a fork's code with secrets, a script an outsider's text is
// written into, a token with more permissions than its job uses, a write to the
// environment of later steps, an action pinned by a name that moves. It runs
// offline, so its verdict follows the commit alone, and it leaves out the audits
// that ask GitHub, such as whether an action's version has a known vulnerability.
//
// It reports what its regular persona does, whatever the severity. The
// configuration, zizmor.yml, turns an audit off, and a comment, "zizmor:
// ignore[<audit>]" and a reason, accepts one finding where it is.
//
// Its receipt examines each file zizmor was given but its configuration, and finds
// each problem at its file, line and column, under the audit's name. A workspace
// with no such file examined nothing.
// +check
func (*ZizmorValidate) Audit(ctx context.Context, ws *dagger.Workspace) error {
	version, err := zizmor.New().Pinned(ctx)
	run := outcome.NewRun("zizmor", version)

	if err == nil {
		err = audit(ctx, auditFiles.Source(ws), run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// args are zizmor's arguments. It names its report's format by version, so that a
// new one does not change what report reads, and takes a file it cannot parse as a
// failure, where it would only warn.
var args = []string{
	"--offline", "--strict-collection", "--no-progress", "--format=json-v1", ".",
}

// audit runs zizmor on source and fills run with the files it was given and what
// it found, and returns why it could not run, if it could not.
func audit(ctx context.Context, source *dagger.Directory, run *sarif.Run) error {
	files, err := audited(ctx, source)
	if err != nil {
		return err
	}

	outcome.Given(run, outcome.KindFile, files...)

	if len(files) == 0 {
		// zizmor fails when it is given nothing to audit.
		run.Invocations[0].WithExecutionSuccessful(true)

		return nil
	}

	// Any status but 0 is an error here, since Dagger caches a run it accepts.
	report, err := zizmor.New(zizmor.ZizmorOpts{Source: source}).Ctr().
		WithExec(args, core.ContainerWithExecOpts{UseEntrypoint: true}).Stdout(ctx)

	var (
		code   int
		stderr string
	)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		code, report, stderr = exited.ExitCode, exited.Stdout, exited.Stderr
	} else if err != nil {
		return err
	}

	return judge(run, code, report, stderr)
}

// audited returns the files of source zizmor audits: all but its configuration.
func audited(ctx context.Context, source *dagger.Directory) ([]string, error) {
	for _, pattern := range configurations {
		source = source.WithoutFiles([]string{pattern})
	}

	entries, err := source.Glob(ctx, "**/*")
	if err != nil {
		return nil, fmt.Errorf("list the files zizmor audits: %w", err)
	}

	files := make([]string, 0, len(entries))

	for _, entry := range entries {
		// Glob gives a directory a trailing slash.
		if !strings.HasSuffix(entry, "/") {
			files = append(files, entry)
		}
	}

	return files, nil
}
