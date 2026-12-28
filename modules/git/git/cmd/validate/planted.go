// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

// The checks that Planted controls, by DAG link.
const (
	conflictMarkersCheck = "dag://#GitValidate.conflictMarkers"
	executablesCheck     = "dag://#GitValidate.executables"
)

const (
	plantedFile = "planted.txt"
	// missing is a directory that is not there, which no check can read.
	missing        = "missing"
	missingMessage = "a workspace that is not there"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A check that finds nothing in any file reads as a workspace with no problem. So this
// runs each check over workspaces of planted files: one it must report, one it must
// pass, and one it cannot read, which must end could not run. It does not read the
// workspace.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *GitValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "git-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *GitValidate) controls() []control.Control {
	onMarkers := func(dir *core.Directory) func(context.Context) error {
		return func(ctx context.Context) error { return v.ConflictMarkers(ctx, dir.AsWorkspace()) }
	}
	onExecutables := func(dir *core.Directory) func(context.Context) error {
		return func(ctx context.Context) error { return v.Executables(ctx, dir.AsWorkspace()) }
	}

	text := core.NewDirectory().WithNewFile(plantedFile, "planted\n")
	unreadable := core.NewDirectory().Directory(missing)

	return []control.Control{
		{
			Check: conflictMarkersCheck, Input: "a file with the start of a conflict",
			Want: outcome.Findings, At: plantedFile, Says: conflictMarker,
			// Made here, so that the check of this repository does not find it.
			Run: onMarkers(text.WithNewFile(plantedFile, strings.Repeat("<", markerLength)+" planted\n")),
		},
		{
			Check: conflictMarkersCheck, Input: "a file with none",
			Want: outcome.Clean, At: plantedFile, Run: onMarkers(text),
		},
		{
			Check: conflictMarkersCheck, Input: missingMessage,
			Want: outcome.CouldNotRun, Says: missing, Run: onMarkers(unreadable),
		},
		{
			Check: executablesCheck, Input: "a file that starts as an ELF binary does",
			Want: outcome.Findings, At: plantedFile, Says: executableBinary,
			Run: onExecutables(text.WithNewFile(plantedFile, "\x7fELF\x02\x01\x01")),
		},
		{
			Check: executablesCheck, Input: "a file of text",
			Want: outcome.Clean, At: plantedFile, Run: onExecutables(text),
		},
		{
			Check: executablesCheck, Input: missingMessage,
			Want: outcome.CouldNotRun, Says: missing, Run: onExecutables(unreadable),
		},
	}
}
