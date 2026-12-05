// Package main is a Dagger module that checks every hand-written shell script
// of the workspace with ShellCheck.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/shellcheck-validate/internal/dagger"
	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
	"dagger/shellcheck-validate/internal/dagger/clients/shfmt"
)

// ShellcheckValidate checks the workspace's shell scripts with ShellCheck.
type ShellcheckValidate struct{}

// scriptsFiles is what Scripts reads: every file, since shfmt finds a script by
// its shebang as well as its name.
var scriptsFiles = workspace.Files{Reads: workspace.AllFiles}

// Scripts fails when ShellCheck finds a problem in a hand-written shell script.
//
// The scripts are the ones shfmt finds, by extension or by a shebang that names
// a shell.
// +check
func (*ShellcheckValidate) Scripts(ctx context.Context, ws *dagger.Workspace) error {
	authored, err := workspace.WithoutGenerated(ctx, scriptsFiles.Source(ws))
	if err != nil {
		return err
	}
	files, err := shfmt.New().Files(ctx, authored)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	_, err = shellcheck.New(shellcheck.ShellcheckOpts{Source: authored}).
		WithExec(files).
		Ctr().
		Sync(ctx)
	return workspace.Explain(err)
}
