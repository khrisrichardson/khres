// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
	planteddirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/betterleaks-validate/internal/dagger"
	"dagger/betterleaks-validate/internal/dagger/clients/betterleaks"
)

// The checks that Planted controls, by DAG link.
const (
	filesCheck   = "dag://#BetterleaksValidate.secrets"
	commitsCheck = "dag://#BetterleaksValidate.commits"
	historyCheck = "dag://#BetterleaksValidate.history"
)

const (
	plantedFile = "planted.txt"
	// harmless is what a planted file with no secret holds.
	harmless = "planted\n"
	// accessRule is betterleaks's rule for a personal access token of GitHub's, and
	// accessPrefix and accessLength its form.
	accessRule   = "github-pat"
	accessPrefix = "ghp_"
	accessLength = 36
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of betterleaks that writes its report another way could have a check find
// nothing, which reads as files with no secret. So this runs each check, on the pinned
// betterleaks and its default rules, over planted files and commits: some with a
// token, some with none, and some that must end could not run. The token is made when
// the check runs, so that no scan of this source finds it, and opens nothing. It does
// not read the workspace, so it says nothing of what the workspace's own
// configuration allows.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *BetterleaksValidate) Planted(ctx context.Context) error {
	version, err := betterleaks.New().Pinned(ctx)

	var controls []control.Control
	if err == nil {
		controls, err = v.controls()
	}

	return control.Check(ctx, "betterleaks-validate planted", version, err, controls...)
}

// token returns a file's contents that have the form of a token.
func token() string {
	sum := sha256.Sum256([]byte(harmless))

	return "token = " + accessPrefix + hex.EncodeToString(sum[:])[:accessLength] + "\n"
}

// controls returns the controls of each check of this module.
func (v *BetterleaksValidate) controls() ([]control.Control, error) {
	holds := func(contents string) planted.Commit {
		return planted.Commit{Message: "plant", Files: map[string]string{plantedFile: contents}}
	}

	clean, cleanHashes, err := planteddirectory.New(holds(harmless))
	if err != nil {
		return nil, err
	}

	leaking, _, err := planteddirectory.New(holds(token()))
	if err != nil {
		return nil, err
	}

	// The token is in no file of the last commit, nor is it one that commit adds.
	removed, _, err := planteddirectory.New(holds(token()), holds(harmless))
	if err != nil {
		return nil, err
	}

	files := core.NewDirectory().WithNewFile(plantedFile, harmless)

	return []control.Control{
		{
			Check: filesCheck, Input: "a file with a token",
			Want: outcome.Findings, At: plantedFile, Says: accessRule,
			Run: on(v.Secrets, files.WithNewFile(plantedFile, token())),
		},
		{
			Check: filesCheck, Input: "a file with none",
			Want: outcome.Clean, At: plantedFile, Run: on(v.Secrets, files),
		},
		{
			Check: filesCheck, Input: "a configuration that does not parse",
			Want: outcome.CouldNotRun, Says: "betterleaks exited 1",
			Run: on(v.Secrets, files.WithNewFile(configs[0], "rules = [\n")),
		},
		{
			Check: commitsCheck, Input: "a commit with a token",
			Want: outcome.Findings, At: plantedFile, Says: accessRule,
			Run: on(v.Commits, leaking),
		},
		{
			Check: commitsCheck, Input: "a commit with none",
			Want: outcome.Clean, At: "git:" + cleanHashes[0], Run: on(v.Commits, clean),
		},
		{
			Check: commitsCheck, Input: "files in no repository",
			Want: outcome.CouldNotRun, Says: "not in a git repository",
			Run: on(v.Commits, files),
		},
		{
			Check: historyCheck, Input: "a token that a later commit removed",
			Want: outcome.Findings, At: plantedFile, Says: accessRule,
			Run: on(v.History, removed),
		},
		{
			Check: historyCheck, Input: "a history with none",
			Want: outcome.Clean, At: "git:" + cleanHashes[0], Run: on(v.History, clean),
		},
		{
			Check: historyCheck, Input: "a shallow clone",
			Want: outcome.CouldNotRun, Says: "the clone is shallow",
			Run: on(v.History, clean.WithNewFile(".git/"+shallowFile, cleanHashes[0]+"\n")),
		},
	}, nil
}

// on returns a run of check on the workspace dir is.
func on(
	check func(context.Context, *dagger.Workspace) error, dir *core.Directory,
) func(context.Context) error {
	return func(ctx context.Context) error { return check(ctx, dir.AsWorkspace()) }
}
