// Package main is a Dagger module that checks every workflow in
// .github/workflows, and the steps of every composite action, with actionlint.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/rhysd/actionlint/pkg/workflow"

	"dagger/actionlint-validate/internal/dagger"
)

// ActionlintValidate checks the workspace's GitHub Actions workflows and
// composite actions with actionlint.
type ActionlintValidate struct{}

// workflowsFiles is what the check of each workflow reads: the workflow and
// the local ones it calls, the local actions, whose action.yml says what inputs
// a step that uses one may pass, and actionlint's configuration.
var workflowsFiles = declaration.Files{
	Collection: workflow.Files,
	Inputs:     []string{workflow.Actions, workflow.Configuration},
}

// Workflows returns the workspace's GitHub Actions workflows, each checked by
// a check of its own that holds only the workflow, the local ones it calls,
// the local actions and actionlint's configuration.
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

// gitFile stands in for the repository's .git, which the source leaves out.
// actionlint reads its configuration and the local actions only in a Git
// repository, which it tells by a .git beside .github/workflows, whatever .git
// holds, and without one skips both without a word.
const gitFile = ".git"

// Workflow is one GitHub Actions workflow.
type Workflow struct {
	// Path is the workflow's path, relative to the workspace.
	Path string
	// Source holds the workflow, the local ones it calls, the local actions
	// and actionlint's configuration.
	Source *dagger.Directory
}

// Lint fails when actionlint finds a problem in the workflow or cannot check it.
//
// A syntax or type error, an unknown input to an action it knows, an expression
// that cannot be evaluated, a script injected from untrusted input, or a
// problem ShellCheck finds in a run: step's shell, which actionlint checks with
// the shellcheck it finds on the PATH, and skips without a word when there is
// none. A local action a step uses, or a local workflow a job calls, must
// exist and take the inputs it is passed, and the workspace's actionlint.yaml,
// when it has one, is obeyed; one actionlint cannot read is why it could not
// run. Its source holds only the workflow, the local ones it calls, the local
// actions and that configuration, so a change to any other file of the
// workspace leaves the check as it was. Its receipt examines those files and
// finds each problem at its file, line and column, under the kind actionlint
// gives it, read from actionlint's own JSON.
// +check
func (w *Workflow) Lint(ctx context.Context) error {
	return receipt(ctx, w.Path, w.present, (*examined).examine)
}

// present returns the workflow for actionlint to read, as it is.
func (w *Workflow) present(context.Context) (*examined, error) {
	return &examined{source: w.Source, path: w.Path}, nil
}
