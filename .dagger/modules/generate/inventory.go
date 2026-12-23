// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/inventory"

	"dagger/generate/internal/dagger"
)

const (
	// inventoryFile is the workspace's bill of materials of what it pins.
	inventoryFile = "pins.json"
	// workspaceName is what that bill names the workspace.
	workspaceName = "github.com/khrisrichardson/khres"
)

// inventoryFiles is what Inventory reads, every file that may hold a marked pin
// and dagger.toml, and writes: the one bill of materials.
var inventoryFiles = declaration.Files{
	Inputs: slices.Concat([]string{declaration.Config}, khrespins.MarkedPatterns),
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{inventoryFile},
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

	marked, err := khrespins.Marked(ctx, directory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	config, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read dagger.toml: %w", err)
	}

	modules, err := daggertoml.Elsewhere(config)
	if err != nil {
		return nil, err
	}

	bom, err := inventory.BOM(workspaceName, marked, modules)
	if err != nil {
		return nil, err
	}

	contents, err := inventory.Marshal(bom)
	if err != nil {
		return nil, err
	}

	return src.WithNewFile(inventoryFile, contents).Changes(src), nil
}
