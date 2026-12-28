// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
	planteddirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/commitlint-validate/internal/dagger/clients/commitlint"
)

const (
	// commitsCheck is the check that Planted controls, by DAG link.
	commitsCheck = "dag://#CommitlintValidate.commits"
	// typed is a message that has a type, and untyped one that has none, which
	// typeRule, the one rule of the planted configuration, refuses.
	typed    = "feat: plant"
	untyped  = "plant"
	typeRule = "type-empty"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of commitlint that writes what it finds another way could have the check
// find nothing, which reads as a message that breaks no rule. So this runs the check,
// on the pinned commitlint, over planted commits: one it must report, one it must
// pass, and one with no rules to judge it by, which must end could not run. It does
// not read the workspace, so it says nothing of the rules the workspace's own
// configuration has.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *CommitlintValidate) Planted(ctx context.Context) error {
	version, err := commitlint.New().Pinned(ctx)

	var controls []control.Control
	if err == nil {
		controls, err = v.controls()
	}

	return control.Check(ctx, "commitlint-validate planted", version, err, controls...)
}

// controls returns the controls of each check of this module.
func (v *CommitlintValidate) controls() ([]control.Control, error) {
	good, goodHashes, err := planteddirectory.New(planted.Commit{Message: typed})
	if err != nil {
		return nil, err
	}

	bad, badHashes, err := planteddirectory.New(planted.Commit{Message: untyped})
	if err != nil {
		return nil, err
	}

	on := func(dir *core.Directory) func(context.Context) error {
		return func(ctx context.Context) error { return v.Commits(ctx, dir.AsWorkspace()) }
	}
	ruled := func(dir *core.Directory) *core.Directory {
		return dir.WithNewFile(".commitlintrc.yaml", "rules:\n  "+typeRule+": [2, never]\n")
	}

	return []control.Control{
		{
			Check: commitsCheck, Input: "a message with no type",
			Want: outcome.Findings, At: "git:" + badHashes[0], Says: typeRule, Run: on(ruled(bad)),
		},
		{
			Check: commitsCheck, Input: "a message with a type",
			Want: outcome.Clean, At: "git:" + goodHashes[0], Run: on(ruled(good)),
		},
		{
			Check: commitsCheck, Input: "a repository with no rules",
			Want: outcome.CouldNotRun, Says: "no commitlint configuration", Run: on(good),
		},
	}, nil
}
