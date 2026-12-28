// Package main is a Dagger module that checks, with reuse, that every file of the
// workspace says who holds its copyright and what license it is under.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/reuse-validate/internal/dagger"
	"dagger/reuse-validate/internal/dagger/clients/reuse"
)

// ReuseValidate checks the licensing of the workspace's files with reuse.
type ReuseValidate struct{}

// licensesFiles is what the check reads: every file, since each has a license.
var licensesFiles = declaration.Files{Inputs: declaration.AllFiles}

// Licenses fails when a file does not say its copyright holder and its license.
//
// It fails too when reuse could not run or could not read a file. A file says both
// in a comment, in a .license file beside it, or in REUSE.toml, as the REUSE
// Specification has it. The text of each license named must be in LICENSES, and each
// text there must be of a license some file names.
//
// Its receipt examines each file reuse names, and finds each file or license reuse
// refuses, under the name reuse's report gives the problem. A workspace with no file
// examined nothing.
// +check
func (*ReuseValidate) Licenses(ctx context.Context, ws *dagger.Workspace) error {
	version, err := reuse.New().Pinned(ctx)
	run := outcome.NewRun("reuse", version)

	if err == nil {
		err = lint(ctx, licensesFiles.Source(ws), run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// lint runs reuse on source and fills run with the files it read and what it found,
// and returns why it could not run, if it could not.
func lint(ctx context.Context, source *dagger.Directory, run *sarif.Run) error {
	// Its report names every file it read, and Dagger cuts short what a command that
	// fails printed, so a status other than 0 is no error here.
	ran := reuse.New(reuse.ReuseOpts{Source: source}).Ctr().
		WithExec([]string{"lint", "--json"}, core.ContainerWithExecOpts{
			UseEntrypoint: true, Expect: core.ReturnTypeAny,
		})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return err
	}

	report, err := ran.Stdout(ctx)
	if err != nil {
		return err
	}

	stderr, err := ran.Stderr(ctx)
	if err != nil {
		return err
	}

	return judge(run, code, report, stderr)
}
