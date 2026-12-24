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

	"dagger/generate/internal/dagger"
	"dagger/generate/inventory"
)

// inventoryFiles is what Inventory reads, every file that may hold a marked pin
// and dagger.toml, and writes: the one bill of materials.
var inventoryFiles = declaration.Files{
	Inputs: slices.Concat([]string{declaration.Config}, khrespins.MarkedPatterns),
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{inventory.File},
	}},
}

// Inventory writes pins.json, a CycloneDX bill of materials of every pin.
//
// Its components are the packages the workspace pins by a marked value,
// # pin: <purl>, in a YAML or Go file, and the modules dagger.toml installs
// from elsewhere, such as the Go SDK. Each is one package at one version, with
// what fixes its content and the files and keys that pin it, so a scanner that
// reads CycloneDX can match it to an advisory. It leaves out what a go.mod or a
// lockfile records, and says so in the file. It fails on a pin whose setter
// names a source and that has no marker, since the bill would leave it out, on
// two digests of one version, and on a module dagger.toml installs that is not
// at a full commit. Its stale check fails when a pin moved and pins.json did
// not.
// +generate
func (*Generate) Inventory(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, inventoryFiles, &cs, &err)

	src := inventoryFiles.Source(ws)

	edits, err := inventory.Edits(ctx, directory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	return directory.Edit(ctx, src, edits)
}
