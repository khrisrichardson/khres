// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/transform/internal/dagger"
)

// advisoriesJSON is advisories.json, which Advisories writes and Floors
// applies.
//
//go:embed advisories.json
var advisoriesJSON []byte

// floorsFiles is what Floors writes, each go.mod and env.yaml, which it reads
// too. It raises, as a floor, each module's requirements, which
// transform/update owns, and the values of the Wolfi pins of each env.yaml,
// which transform/pins owns, and owns neither; it may also raise the
// requirements go mod tidy derives, as a normalizer may. It reads
// advisories.json from this module. A declaration is read from its source,
// so it names the parts it floors, as the blank imports in advisories.go name
// the sources, until both are generated.
var floorsFiles = declaration.Files{
	Outputs: []declaration.Output{
		{
			Kind: declaration.Shared, Floor: true,
			Paths: []string{declaration.GoMods}, Part: module.GoRequires(),
		},
		{Kind: declaration.Shared, Paths: []string{declaration.GoMods}, Part: module.Tidy()},
		{
			Kind: declaration.Shared, Floor: true,
			Paths: []string{"**/" + envFile}, Part: khrespins.SourceSetters(),
		},
	},
}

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
