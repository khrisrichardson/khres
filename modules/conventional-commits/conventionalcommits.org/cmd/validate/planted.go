// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
	planteddirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

const (
	// commitsCheck is the check that Planted controls, by DAG link.
	commitsCheck = "dag://#ConventionalcommitsOrgValidate.commits"
	// typed is a header a release counts.
	typed = "feat: plant"
	// record is a decision record, of adr-tools' form, up to its decision.
	record     = "# Planted\n\n## Context\n\nNone.\n\n## Decision\n\n"
	recordFile = "planted.md"
)

// Planted fails when the check of commits misses a planted problem.
//
// It fails too when the check reports a planted commit with no problem, or passes
// files it cannot judge.
//
// A check that reads no message, trailer or change reads as a commit with no problem.
// So this runs the check over planted commits: one that breaks each rule a single
// commit can break, one that breaks none, and files in no repository, which must end
// could not run. It does not read the workspace.
//
// It does not control the rule that a merge brings in one commit, nor the check of
// Dagger interfaces.
//
// Its receipt examines the check, and finds each control that did not end as it must.
// +check
func (v *ConventionalcommitsOrgValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	var controls []control.Control
	if err == nil {
		controls, err = v.controls()
	}

	return control.Check(ctx, "conventionalcommits-org-validate planted", version, err,
		controls...)
}

// controls returns the controls of the check of commits.
func (v *ConventionalcommitsOrgValidate) controls() ([]control.Control, error) {
	on := func(dir *core.Directory) func(context.Context) error {
		return func(ctx context.Context) error { return v.Commits(ctx, dir.AsWorkspace()) }
	}

	decides := func(decision string) planted.Commit {
		return planted.Commit{
			Message: typed, Files: map[string]string{recordFile: record + decision + "\n"},
		}
	}

	var out []control.Control

	for _, c := range []struct {
		input, rule string
		commits     []planted.Commit
	}{
		{"a header with no type", "header", []planted.Commit{{Message: "plant"}}},
		{"a trailer that names no issue", "trailers", []planted.Commit{
			{Message: typed + "\n\nA body.\n\nRefs: planted\n"},
		}},
		{
			"a decision changed with no reason", "decision-reason",
			[]planted.Commit{decides("Yes."), decides("No.")},
		},
		{input: "a commit with nothing wrong", commits: []planted.Commit{{Message: typed}}},
	} {
		repository, hashes, err := planteddirectory.New(c.commits...)
		if err != nil {
			return nil, err
		}

		want := outcome.Findings
		if c.rule == "" {
			want = outcome.Clean
		}

		out = append(out, control.Control{
			Check: commitsCheck, Input: c.input, Want: want,
			At: "git:" + hashes[len(hashes)-1], Says: c.rule, Run: on(repository),
		})
	}

	return append(out, control.Control{
		Check: commitsCheck, Input: "files in no repository",
		Want: outcome.CouldNotRun, Says: "not in a git repository",
		Run: on(core.NewDirectory().WithNewFile(recordFile, record)),
	}), nil
}
