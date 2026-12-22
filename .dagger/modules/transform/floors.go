// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"

	"dagger/transform/internal/dagger"
)

// advisoriesJSON is advisories.json, which Advisories writes and Floors
// applies.
//
//go:embed advisories.json
var advisoriesJSON []byte

// floorsFiles is what Floors writes: what every source of advisories raises,
// as advisories.gen.go joins each source's outputs, of the files it reads too.
// A source raises as a floor what another output owns, such as a module's
// requirements or a pin's value, and owns none of it. It reads
// advisories.json from this module.
var floorsFiles = declaration.Files{Outputs: advisorySourceOutputs}

// Floors raises every pin past its known vulnerabilities.
//
// Each source of advisories an ecosystem registers raises each pin in its
// files that a vulnerability advisories.json records affects out of its
// reach, as the source decides, offline, and never down. It reads no
// vulnerability database, only the file, which Advisories rewrites with
// --network, so it runs in every reconcile, and its stale check holds every
// file to the floors. With nothing below a floor, it changes nothing.
// +generate
func (*Transform) Floors(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, floorsFiles, &cs, &err)

	source := floorsFiles.Source(ws)
	out := source

	for _, pattern := range advisories.Files() {
		files, err := source.Glob(ctx, pattern)
		if err != nil {
			return nil, err
		}

		for _, file := range files {
			contents, err := source.File(file).Contents(ctx)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}

			raised, err := advisories.Raise(advisoriesJSON, file, contents)
			if err != nil {
				return nil, err
			}

			if raised != contents {
				out = out.WithNewFile(file, raised)
			}
		}
	}

	return out.Changes(source), nil
}
