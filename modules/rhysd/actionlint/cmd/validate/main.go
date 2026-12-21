// Package main is a Dagger module that checks every workflow in
// .github/workflows with actionlint.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/collection"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/rhysd/actionlint/pkg/workflow"

	"dagger/actionlint-validate/internal/dagger"
	"dagger/actionlint-validate/internal/dagger/clients/actionlint"
	"dagger/actionlint-validate/internal/dagger/clients/shellcheck"
)

// ActionlintValidate checks the workspace's GitHub Actions workflows with
// actionlint.
type ActionlintValidate struct{}

// workflowsFiles is what the check of each workflow reads: the workflow, and
// the local actions, whose action.yml says what inputs a step that uses one
// may pass.
var workflowsFiles = declaration.Files{
	Collection: workflow.Files,
	Inputs:     []string{workflow.Actions},
}

// Workflows returns the workspace's GitHub Actions workflows, each checked by
// a check of its own that holds only the workflow and the local actions.
func (*ActionlintValidate) Workflows(
	ctx context.Context, ws *dagger.Workspace,
) (*Workflows, error) {
	paths, root, err := collection.Root(ctx, ws, workflowsFiles)
	if err != nil {
		return nil, err
	}

	return &Workflows{Paths: paths, Root: root}, nil
}

// Workflows are the workspace's GitHub Actions workflows, keyed by path.
// +collection
type Workflows struct {
	// Paths are the workflows' paths, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any workflow's check may read.
	Root *dagger.Directory
}

// Workflow returns the workflow at path.
// +get
func (w *Workflows) Workflow(ctx context.Context, path string) (*Workflow, error) {
	source, err := collection.Source(ctx, w.Root, workflowsFiles, path)
	if err != nil {
		return nil, err
	}

	return &Workflow{Path: path, Source: source}, nil
}

// Workflow is one GitHub Actions workflow.
type Workflow struct {
	// Path is the workflow's path, relative to the workspace.
	Path string
	// Source holds the workflow and the local actions.
	Source *dagger.Directory
}

// Lint fails when actionlint finds a problem in the workflow or cannot check it.
//
// A syntax or type error, an unknown input to an action it knows, an expression
// that cannot be evaluated, a script injected from untrusted input, or a
// problem ShellCheck finds in a run: step's shell, which actionlint checks with
// the shellcheck it finds on the PATH, and skips without a word when there is
// none. Its source holds only the workflow and the local actions, so a change
// to any other file of the workspace leaves the check as it was.
// +check
func (w *Workflow) Lint(ctx context.Context) error {
	lint := actionlint.New(actionlint.ActionlintOpts{Source: w.Source, Args: []string{w.Path}})

	return lint.WithCtr(shellcheck.New().Install(lint.Ctr())).Check(ctx)
}
