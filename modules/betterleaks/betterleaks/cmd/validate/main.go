// Package main is a Dagger module that checks the workspace, and the commits a
// change adds, for secrets with betterleaks.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/betterleaks-validate/internal/dagger"
	"dagger/betterleaks-validate/internal/dagger/clients/betterleaks"
)

// config is the workspace's betterleaks configuration: the default rules, and
// the values that name a secret rather than hold one.
const config = ".betterleaks.toml"

// BetterleaksValidate checks the workspace, and the commits a change adds, for
// secrets with betterleaks.
type BetterleaksValidate struct{}

// secretsFiles is what Secrets reads: every file, since a secret may be in any.
var secretsFiles = declaration.Files{Inputs: declaration.AllFiles}

// Secrets fails when betterleaks finds a secret in a file of the workspace.
//
// It scans the files Git would commit, with the rules in .betterleaks.toml,
// which are betterleaks's defaults with the values that only name a secret
// allowed. Each finding is printed with its file and line and the secret
// redacted, and none is sent to a provider to validate it. The commits are
// scanned by Commits.
// +check
func (*BetterleaksValidate) Secrets(ctx context.Context, ws *dagger.Workspace) error {
	_, err := betterleaks.New(betterleaks.BetterleaksOpts{Source: secretsFiles.Source(ws)}).
		Dir().
		WithExec(slices.Concat(flags, []string{"."})).
		Stdout(ctx)

	return declaration.Explain(err)
}

// flags are what each scan runs betterleaks with: .betterleaks.toml's rules,
// each finding printed, and its secret redacted.
var flags = []string{"--no-banner", "--no-color", "--verbose", "--redact", "--config=" + config}

// commitsFiles is what Commits reads: the history it scans HEAD's commits in,
// and .betterleaks.toml.
var commitsFiles = declaration.Files{Inputs: []string{config}, History: true}

// Commits fails when betterleaks finds a secret in a commit HEAD adds.
//
// The tree's scan misses a secret one commit adds and a later one removes,
// though it stays in the history. Commits scans each commit HEAD adds with
// betterleaks git, the same rules and the same redaction as Secrets, in the
// workspace's own history, which Dagger gives as a self-contained .git for
// HEAD. The commits are those the commit-message checks read: of a merge, such
// as the one a forge checks a pull request at, every commit the merge brings in
// over its first parent; of any other commit, HEAD alone.
// +check
func (*BetterleaksValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	repo := commitsFiles.Git(ws)

	options, err := headLogOptions(ctx, repo.Head().TargetCommit())
	if err != nil {
		return err
	}

	src := commitsFiles.Source(ws).WithDirectory(".git", repo.Directory())

	_, err = betterleaks.New(betterleaks.BetterleaksOpts{Source: src}).
		Git().
		WithExec(slices.Concat(flags, []string{"--log-opts=" + options, "."})).
		Stdout(ctx)
	if err != nil {
		return fmt.Errorf("a commit HEAD adds holds a secret: %w", declaration.Explain(err))
	}

	return nil
}

// headLogOptions returns the git log options of the commits commit adds.
func headLogOptions(ctx context.Context, commit *core.GitCommit) (string, error) {
	sha, err := commit.SHA(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD: %w", err)
	}

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's parents: %w", err)
	}

	return logOptions(sha, parents), nil
}

// logOptions returns the git log options that list the commits head, whose
// parents are parents, adds: those reachable from head but not from its first
// parent, or head alone when it has none. They keep the file changes
// betterleaks git reads by default, which options of its own replace.
func logOptions(head string, parents []string) string {
	const changes = "--full-history --diff-filter=tuxdb "

	if len(parents) == 0 {
		return changes + "--max-count=1 " + head
	}

	return changes + parents[0] + ".." + head
}
