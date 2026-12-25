// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/engine"
	"dagger/generate/internal/dagger"
)

// engineFiles is what Engine reads, dagger.toml's release and the pins, and
// writes: the values of the setters that name dagger.toml. The release's
// digests it fetches are fixed by its version, so only a change here changes
// what it writes.
var engineFiles = declaration.Files{
	Inputs: slices.Concat([]string{declaration.Config}, khrespins.Patterns),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: declaration.YAMLFiles,
		Part: khrespins.FileSetters(declaration.Config),
	}},
}

// Engine pins every Dagger CLI and engine the workspace names to one release.
//
// That is the release dagger.toml's modules are generated for.
//
// The modules target the engine release that targetVersion in dagger.toml
// names, and a CLI and engine of another release may not speak to them. A
// value says it follows that release in its setter, as
// registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest} for the
// engine image, or ${dagger.toml}@${dagger.toml@linux/amd64} for the CLI
// archive of a platform, and Engine writes every such value, in any YAML file
// of the workspace. Each names its release and its digest, the one immutable
// reference, so an install verifies the archive against a checksum committed
// here rather than one fetched beside it. Engine fails on a value whose setter
// names dagger.toml in another form, and on one whose marker, # pin: <purl>,
// names another package than the one it writes, such as another platform's
// archive. A workflow step that runs .github/actions/dagger takes the CLI
// archive and the engine image as inputs, and Engine fails on such a step whose
// inputs lack those setters. An upgrade is then one edit, to targetVersion. Dagger does not
// sign the engine image or the CLI, so the digests fix them without proving who
// built them. Its stale check fails when a pin names another release.
// +generate
func (*Generate) Engine(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, engineFiles, &cs, &err)

	src := engineFiles.Source(ws)

	edits, err := engine.Edits(ctx, directory.Tree{Directory: src}, engine.Release)
	if err != nil {
		return nil, err
	}

	return directory.Edit(ctx, src, edits)
}
