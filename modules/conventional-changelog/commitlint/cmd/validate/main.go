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
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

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

// mergeSuffix is what a forge appends to a pull request's header when it
// squashes the request into one commit: a space and the request's number, such
// as " (#31)".
var mergeSuffix = regexp.MustCompile(` \(#\d+\)$`)

// Commits fails when HEAD's message breaks the workspace's commitlint rules.
//
// It fails too when commitlint could not run, as it could not without a
// configuration, or with one that it cannot read or that has no rules.
//
// commitlint reads the message on standard input, as its author wrote it:
// without the suffix a squash merge appends to the header, which would
// otherwise count against the header's length. Of a merge, such as the one a
// forge checks a pull request at, it reads the last parent's message, the
// commit merged in.
//
// Its receipt examines that commit, by its hash, which commitlint is given and
// says nothing of. Each rule the message breaks is a result at the commit, since
// commitlint does not say where in the message.
// +check
func (*CommitlintValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	run := commitsRun(ctx, ws, commitsFiles, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// CommitsReport returns the SARIF 2.1.0 log of the run Commits judges, however
// it ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined: HEAD's commit, by its
// hash, given, since commitlint does not say what it read.
func (*CommitlintValidate) CommitsReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. commitlint runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := commitsRun(ctx, ws, commitsFiles, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("commits.sarif", log), nil
}

// commitsRun returns the receipt of a run of commitlint on HEAD's message,
// which reads what files declares, however it ended, given nonce when the caller
// made one.
func commitsRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files, nonce string,
) *sarif.Run {
	run, err := examine(ctx, files.Source(ws), files.Git(ws).Head(), nonce)
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}

// examine runs commitlint, with src's configuration, on head's message, and
// returns its receipt, and why it could not, if it could not.
func examine(
	ctx context.Context, src *core.Directory, head *core.GitRef, nonce string,
) (*sarif.Run, error) {
	version, err := commitlint.New().Pinned(ctx)
	run := outcome.NewRun("commitlint", version)

	if err != nil {
		return run, err
	}

	err = configured(ctx, src)
	if err != nil {
		return run, err
	}

	sha, message, err := headMessage(ctx, head)
	if err != nil {
		return run, err
	}

	ctr := commitlint.New(commitlint.CommitlintOpts{Source: src}).Ctr()

	return run, lint(ctx, declaration.WithNonce(ctr, nonce), run,
		"git:"+sha, withoutMergeSuffix(message))
}

// configured fails when src has no configuration to judge a message by:
// commitlint reports that as it does a broken rule, with the same status.
func configured(ctx context.Context, src *core.Directory) error {
	configs, err := src.Entries(ctx)
	if err != nil {
		return fmt.Errorf("find commitlint's configuration: %w", err)
	}

	if len(configs) == 0 {
		return errors.New("the workspace has no commitlint configuration, such as a " +
			".commitlintrc.yaml, so there are no rules to check HEAD's message against")
	}

	return nil
}

// headMessage returns the hash and the message of the commit head names, or of a
// merge, its last parent's: the commit merged in.
func headMessage(ctx context.Context, head *core.GitRef) (sha, message string, err error) {
	commit := head.TargetCommit()

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return "", "", fmt.Errorf("read HEAD's parents: %w", err)
	}

	if len(parents) > 1 {
		commit = head.AsRepository().Commit(parents[len(parents)-1])
	}

	if sha, err = commit.SHA(ctx); err != nil {
		return "", "", fmt.Errorf("read HEAD's hash: %w", err)
	}

	if message, err = commit.Message(ctx); err != nil {
		return "", "", fmt.Errorf("read HEAD's message: %w", err)
	}

	return sha, message, nil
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
