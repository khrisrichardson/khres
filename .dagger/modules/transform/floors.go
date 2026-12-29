// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/transform/floors"
	"dagger/transform/internal/dagger"
	"dagger/transform/updates"
)

// advisoriesJSON is advisories.json, which Advisories writes, Floors applies
// and HeldFixes judges by.
//
//go:embed advisories.json
var advisoriesJSON []byte

// floorsFiles is what Floors writes: what every source of advisories raises,
// as advisories.gen.go joins each source's outputs, of the files it reads too.
// A source raises as a floor what another output owns, such as a module's
// requirements or a pin's value, and owns none of it. It reads the update
// policy, and advisories.json from this module.
var floorsFiles = declaration.Files{
	Inputs: slices.Concat(advisorySourceFiles, []string{updates.File}), Outputs: advisorySourceOutputs,
}

// Floors raises every pin past its known vulnerabilities.
//
// Each source of advisories an ecosystem registers raises each pin in its
// files that a vulnerability advisories.json records affects out of its
// reach, as the source decides, offline, and never down. A pin that a rule of
// update-policy.yaml keeps from its fix stays, and so does one whose fix would
// move another past its rule: HeldFixes names each. It reads no
// vulnerability database, only the file, which Advisories rewrites with
// --network, so it runs in every reconcile, and its stale check holds every
// file to the floors. With nothing below a floor, it changes nothing.
// +generate
func (*Transform) Floors(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, floorsFiles, &cs, &err)

	source := floorsFiles.Source(ws)

	floored, err := floors.Of(ctx, treedirectory.Tree{Directory: source}, advisoriesJSON)
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, source, floored.Edits)
}
