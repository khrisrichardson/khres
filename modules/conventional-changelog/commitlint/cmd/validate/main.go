// Package main is a Dagger module that checks the message of the repository's
// last commit with commitlint.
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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/commitlint-validate/internal/dagger"
	"dagger/commitlint-validate/internal/dagger/clients/commitlint"
)

// CommitlintValidate checks the repository's commits with commitlint.
type CommitlintValidate struct{}

// commitsFiles is what Commits reads: the files commitlint looks for its
// configuration in, and the history it reads HEAD's message from.
var commitsFiles = declaration.Files{
	Inputs:  []string{".commitlintrc*", "commitlint.config.*"},
	History: true,
}

// messageFile is the name Commits gives the file it passes the message in, the
// one git writes a commit's message to.
const messageFile = "COMMIT_EDITMSG"

// mergeSuffix is what a forge appends to a pull request's header when it
// squashes the request into one commit: a space and the request's number, such
// as " (#31)".
var mergeSuffix = regexp.MustCompile(` \(#\d+\)$`)

// Commits fails when HEAD's message breaks the workspace's commitlint rules.
//
// It fails too when commitlint could not run, as it could not without a
// configuration, or with one it cannot read.
//
// commitlint reads the message on standard input, as its author wrote it:
// without the suffix a squash merge appends to the header, which would
// otherwise count against the header's length. Of a merge, such as the one a
// forge checks a pull request at, it reads the last parent's message, the
// commit merged in.
//
// commitlint runs with --strict, under which it exits 2 or 3 for what it finds
// and 1 only for a failure of its own; without it, both exit 1.
// +check
func (*CommitlintValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	src := commitsFiles.Source(ws)

	file, err := judged(ctx, src, commitsFiles.Git(ws).Head())
	if err != nil {
		pinned, pinErr := commitlint.New().Pinned(ctx)
		run := outcome.NewRun("commitlint", pinned)

		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(errors.Join(err, pinErr)))
		outcome.Record(ctx, run)

		return outcome.Err(run)
	}

	return commitlint.New(commitlint.CommitlintOpts{Source: src, Args: []string{"--strict"}}).
		WithStdin(file).
		Check(ctx)
}

// judged returns the file that holds the message commitlint reads, head's, and
// fails when src has no configuration to judge it by: commitlint reports that
// as it does a broken rule, with the same status.
func judged(ctx context.Context, src *core.Directory, head *core.GitRef) (*core.File, error) {
	configs, err := src.Entries(ctx)
	if err != nil {
		return nil, fmt.Errorf("find commitlint's configuration: %w", err)
	}

	if len(configs) == 0 {
		return nil, errors.New("the workspace has no commitlint configuration, such as a " +
			".commitlintrc.yaml, so there are no rules to check HEAD's message against")
	}

	message, err := headMessage(ctx, head)
	if err != nil {
		return nil, err
	}

	return core.NewDirectory().
		WithNewFile(messageFile, withoutMergeSuffix(message)).
		File(messageFile), nil
}

// headMessage returns the message of the commit head names, or of a merge, its
// last parent's: the commit merged in.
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
