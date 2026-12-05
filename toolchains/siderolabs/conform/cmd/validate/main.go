// Package main is a Dagger module that checks the workspace's commits with
// conform.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/conform-validate/internal/dagger"
	"dagger/conform-validate/internal/dagger/clients/conform"
)

// ConformValidate checks the workspace's commits with conform.
type ConformValidate struct{}

// Commits fails when the commit at HEAD breaks the workspace's .conform.yaml.
//
// It runs conform enforce, as Talos's make conformance does, against the
// workspace's own history, which Dagger gives as a self-contained .git for
// HEAD, from a checkout or a linked worktree alike. A workspace with no
// .conform.yaml has no policy to check; one without a HEAD commit has no
// history to check it against, and fails.
// +check
func (*ConformValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	src := ws.Directory("/", dagger.WorkspaceDirectoryOpts{
		Exclude: []string{"**/node_modules", ".git"},
	})
	if ok, err := src.Exists(ctx, ".conform.yaml"); err != nil || !ok {
		return err
	}
	src = src.WithDirectory(".git", ws.Git().Directory())
	_, err := conform.New(conform.ConformOpts{Source: src}).Enforce().Stdout(ctx)
	if err != nil {
		return fmt.Errorf("HEAD breaks .conform.yaml: %w", workspace.Explain(err))
	}
	return nil
}
