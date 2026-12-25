// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/generate/internal/dagger"
	"dagger/generate/inventory"
)

// inventoryFiles is what Inventory reads and writes.
var inventoryFiles = inventory.Files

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

	return edited(ctx, inventory.Generator, src, nil)
}
