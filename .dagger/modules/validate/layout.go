// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/internal/dagger"
	"dagger/validate/layout"
)

// layoutFiles is what Layout reads: the modules dagger.toml records, which
// say which projects run, and what each project holds.
var layoutFiles = declaration.Files{Inputs: layout.Inputs}

// Layout fails when a project's README is missing or lacks a section's markers.
//
// This repository keeps one project per upstream repository, at
// modules/<owner>/<repo>. Each has a README, where a reviewer starts, and
// transform/docs fills its sections only between their BEGIN and END markers,
// so a project's README holds the markers of every section it can fill:
// running, for a project with modules or a KRM function, modules, for one with
// modules, and library, for one with Go packages others import. Where a module
// lies says nothing about it, so its place is not checked. The library modules
// assume none of this; it is this repository's own. Its receipt examines each
// project, and finds each missing README, at the project, and each missing
// section, at its README.
// +check
func (*Validate) Layout(ctx context.Context, ws *dagger.Workspace) error {
	return verdict(ctx, layout.Check, layoutFiles.Source(ws))
}
