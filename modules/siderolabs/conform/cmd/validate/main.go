// Package main is a Dagger module that checks the workspace's commits with
// conform.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/conform-validate/internal/dagger"
	"dagger/conform-validate/internal/dagger/clients/conform"
)

// ConformValidate checks the workspace's commits with conform.
type ConformValidate struct{}

// commitsFiles is what Commits reads: .conform.yaml, and the history it holds
// HEAD's commits to.
var commitsFiles = declaration.Files{Inputs: []string{".conform.yaml"}, History: true}

// messageFile is the name of the file Commits passes conform the message in,
// the one Git writes a commit's message to.
const messageFile = "COMMIT_EDITMSG"

// mergeSuffix is what GitHub appends to a pull request's header when it squashes
// the pull request into one commit: a space and the request's number, such as
// " (#31)".
var mergeSuffix = regexp.MustCompile(` \(#\d+\)$`)

// Commits fails when the commit at HEAD breaks the workspace's .conform.yaml.
//
// It runs conform enforce, as Talos's make conformance does, against the
// workspace's own history, which Dagger gives as a self-contained .git for
// HEAD, from a checkout or a linked worktree alike. A workspace with no
// .conform.yaml fails, since a pass would say its commits were checked when
// nothing was; one without a HEAD commit has no history to check them
// against, and fails too.
//
// conform checks HEAD's message as its author wrote it: without the suffix a
// squash merge appends to the header, which the author never wrote and which
// would otherwise count against the header's limits. Of a merge, such as the
// one GitHub checks a pull request at, it checks the last parent's message, as
// conform itself reads one.
// +check
func (*ConformValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	src := commitsFiles.Source(ws)

	ok, err := src.Exists(ctx, ".conform.yaml")
	if err != nil {
		return err
	}

	if !ok {
		return errors.New("the workspace has no .conform.yaml, so there is no policy to " +
			"check HEAD against: add one, or leave this check out")
	}

	git := commitsFiles.Git(ws)

	message, err := headMessage(ctx, git.Head())
	if err != nil {
		return err
	}

	src = src.WithDirectory(".git", git.Directory())
	file := core.NewDirectory().
		WithNewFile(messageFile, withoutMergeSuffix(message)).
		File(messageFile)

	_, err = conform.New(conform.ConformOpts{Source: src}).Enforce().
		WithFile("--commit-msg-file", file).
		Stdout(ctx)
	if err != nil {
		return fmt.Errorf("HEAD breaks .conform.yaml: %w", declaration.Explain(err))
	}

	return nil
}

// headMessage returns the message of the commit head names, or of a merge, its
// last parent's: the commit merged in, as conform reads a merge's message.
func headMessage(ctx context.Context, head *core.GitRef) (string, error) {
	commit := head.TargetCommit()

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's parents: %w", err)
	}

	if len(parents) > 1 {
		commit = head.AsRepository().Commit(parents[len(parents)-1])
	}

	message, err := commit.Message(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's message: %w", err)
	}

	return message, nil
}

// withoutMergeSuffix returns message with mergeSuffix removed from the end of
// its header, its first line.
func withoutMergeSuffix(message string) string {
	header, body, found := strings.Cut(message, "\n")

	header = mergeSuffix.ReplaceAllString(header, "")
	if !found {
		return header
	}

	return header + "\n" + body
}
