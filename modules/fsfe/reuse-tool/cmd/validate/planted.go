// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/reuse-validate/internal/dagger/clients/reuse"
)

const (
	// licensesCheck is the check that Planted controls, by DAG link.
	licensesCheck = "dag://#ReuseValidate.licenses"
	// plantedFile is the planted file whose license is checked.
	plantedFile = "planted.txt"
	// settings is where reuse is told of files that do not say their license.
	settings = "REUSE.toml"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of reuse that writes its report another way could have the check find
// nothing, which reads as files that all say their license.
// So this runs each check, on the pinned reuse, over workspaces of planted files:
// one it must report, one it must pass, and one that must end could not run. It does
// not read the workspace, so it says nothing of what the
// workspace's own REUSE.toml says for its files.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *ReuseValidate) Planted(ctx context.Context) error {
	version, err := reuse.New().Pinned(ctx)

	return control.Check(ctx, "reuse-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *ReuseValidate) controls() []control.Control {
	on := func(dir *core.Directory) func(context.Context) error {
		return func(ctx context.Context) error { return v.Licenses(ctx, dir.AsWorkspace()) }
	}

	// REUSE-IgnoreStart
	licensed := core.NewDirectory().
		WithNewFile(texts+"/MIT.txt", "planted\n").
		WithNewFile(plantedFile,
			"SPDX-FileCopyrightText: 2026 Planted\nSPDX-License-Identifier: MIT\n")
	// REUSE-IgnoreEnd

	return []control.Control{
		{
			Check: licensesCheck, Input: "a file with no license",
			Want: outcome.Findings, At: plantedFile, Says: "missing-license",
			Run: on(licensed.WithNewFile(plantedFile, "planted\n")),
		},
		{
			Check: licensesCheck, Input: "a file with a license",
			Want: outcome.Clean, At: plantedFile, Run: on(licensed),
		},
		{
			Check: licensesCheck, Input: "a REUSE.toml that does not parse",
			Want: outcome.CouldNotRun, Says: settings,
			Run: on(licensed.WithNewFile(settings, "version = [\n")),
		},
	}
}
