// Package main is a Dagger module that checks every workflow in
// .github/workflows with actionlint.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/outcome"

	"dagger/actionlint-validate/internal/dagger"
	"dagger/actionlint-validate/internal/dagger/clients/actionlint"
	"dagger/actionlint-validate/internal/dagger/clients/shellcheck"
)

// workflows match the GitHub Actions workflows.
var workflows = []string{".github/workflows/*.yaml", ".github/workflows/*.yml"}

// ActionlintValidate checks the workspace's GitHub Actions workflows with
// actionlint.
type ActionlintValidate struct{}

// workflowsFiles is what Workflows reads: the workflows, and the local
// actions, whose action.yml says what inputs a step that uses one may pass.
var workflowsFiles = declaration.Files{Inputs: append([]string{".github/actions/**"}, workflows...)}

// Workflows fails when actionlint finds a problem in a workflow, or there is none.
//
// A syntax or type error, an unknown input to an action it knows, an expression
// that cannot be evaluated, a script injected from untrusted input, or a
// problem ShellCheck finds in a run: step's shell, which actionlint checks with
// the shellcheck it finds on the PATH, and skips without a word when there is
// none.
// +check
func (*ActionlintValidate) Workflows(ctx context.Context, ws *dagger.Workspace) error {
	src := workflowsFiles.Source(ws)

	var args []string

	for _, pattern := range workflows {
		files, err := src.Glob(ctx, pattern)
		if err != nil {
			return fmt.Errorf("find workflows: %w", err)
		}

		args = append(args, files...)
	}

	lint := actionlint.New(actionlint.ActionlintOpts{Source: src, Args: args})

	if len(args) == 0 {
		// The workflows are what it judges, and a workspace with none gives
		// it nothing to examine, which is no pass.
		version, err := lint.Pinned(ctx)
		if err != nil {
			return err
		}

		return outcome.Nothing(ctx, "actionlint", version)
	}

	return lint.WithCtr(shellcheck.New().Install(lint.Ctr())).Check(ctx)
}
