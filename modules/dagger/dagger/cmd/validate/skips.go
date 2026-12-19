// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/dagger-validate/internal/dagger"
)

// skipsFiles is what Skips reads: the workspace's configuration, which sets
// the skips, and the modules, whose functions they name.
var skipsFiles = declaration.Files{Inputs: declaration.ModuleFiles, DaggerModules: true}

// Skips fails when a skip in dagger.toml names no function of its module.
//
// A module's check.skip, generate.skip or up.skip removes the functions it
// names from what the workspace checks, generates or serves. One that names
// no function, after a rename or a removal, removes nothing and says nothing,
// so each must name a function of its module's main object, by name. Dagger
// does not report such a pattern itself (dagger/dagger#15629); this check is
// removed once it does.
// +check
func (*DaggerValidate) Skips(ctx context.Context, ws *dagger.Workspace) error {
	_, err := skip.Skipped(ctx, skipsFiles.Workspace(ws))

	return err
}
