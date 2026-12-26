// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/rhysd/actionlint/pkg/action"
	"github.com/khrisrichardson/khres/modules/rhysd/actionlint/pkg/workflow"

	"dagger/actionlint-validate/internal/dagger"
)

// presented is where the workflow that has a composite action's steps is, for
// actionlint to read. The source of the action's check holds no workflow.
const presented = ".github/workflows/action.yaml"

// compositeActionsFiles is what the check of each composite action reads: the
// action, the local actions, whose action.yml says what inputs a step that uses
// one may pass, and actionlint's configuration.
var compositeActionsFiles = declaration.Files{
	Collection: action.Files,
	Inputs:     []string{workflow.Actions, workflow.Configuration},
}

// CompositeActions returns the workspace's composite GitHub actions, each
// checked by a check of its own that holds only the action, the local actions
// and actionlint's configuration.
func (*ActionlintValidate) CompositeActions(
	ctx context.Context, ws *dagger.Workspace,
) (*CompositeActions, error) {
	paths, root, err := collection.Root(ctx, ws, compositeActionsFiles)
	if err != nil {
		return nil, err
	}

	return &CompositeActions{Paths: paths, Root: root}, nil
}

// CompositeActions are the workspace's composite GitHub actions, keyed by the
// path of their metadata file.
// +collection
type CompositeActions struct {
	// Paths are the paths of the actions' metadata files, relative to the
	// workspace.
	// +keys
	Paths []string
	// Root holds what any action's check may read.
	Root *dagger.Directory
}

// CompositeAction returns the composite action whose metadata file is at path.
// +get
func (c *CompositeActions) CompositeAction(
	ctx context.Context, path string,
) (*CompositeAction, error) {
	source, err := collection.Source(ctx, c.Root, compositeActionsFiles, path)
	if err != nil {
		return nil, err
	}

	return &CompositeAction{Path: path, Source: source}, nil
}

// CompositeAction is one composite GitHub action.
type CompositeAction struct {
	// Path is the path of the action's metadata file, relative to the workspace.
	Path string
	// Source holds the action, the local actions and actionlint's configuration.
	Source *dagger.Directory
}

// Lint fails when actionlint finds a problem in the action's steps or cannot check them.
//
// actionlint checks no step of an action itself, so it is given a workflow of
// one job that has them, on a Linux runner. It finds in them what it finds in a
// workflow's: an expression that names an input the action does not have, a
// script injected from untrusted input, an input another local action does not
// take, or a problem ShellCheck finds in a run: step's shell. The steps must be
// a block sequence, one to a "- ", as each line then stays as the action has it.
// What an action's steps may not do and a workflow's may, such as leave out
// their shell or read a secret, it does not find. Its receipt examines the
// action, and finds each problem at its line and column of the action's file.
// +check
func (c *CompositeAction) Lint(ctx context.Context) error {
	return receipt(ctx, c.Path, c.present, (*examined).examine)
}

// present returns the workflow of one job that has the action's steps, for
// actionlint to read, with where in the action's file a problem of it is.
func (c *CompositeAction) present(ctx context.Context) (*examined, error) {
	contents, err := c.Source.File(c.Path).Contents(ctx)
	if err != nil {
		return nil, err
	}

	steps, err := action.Read(contents)
	if err != nil {
		return nil, err
	}

	return &examined{
		source: c.Source.WithNewFile(presented, steps.Contents),
		path:   presented,
		place: func(p problem) problem {
			p.Path = c.Path
			p.Line, p.Column = steps.Place(p.Line, p.Column)

			return p
		},
	}, nil
}
