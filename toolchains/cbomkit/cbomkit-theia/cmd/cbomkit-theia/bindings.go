// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// dagger-generate/toolchains writes this file from templates/bindings.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	"path"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/cbomkit-theia/internal/dagger"
	cobragenerate "dagger/cbomkit-theia/internal/dagger/clients/cobra-generate"
)

// bindingsFile is the file Bindings writes.
const bindingsFile = "commands.gen.go"

// bindingsDepth is how many verbs deep Bindings walks the subcommands.
const bindingsDepth = 3

// bindingsFiles is what Bindings writes, bindingsFile, which it derives from
// the pinned cbomkit-theia rather than from the workspace.
var bindingsFiles = workspace.Files{
	Writes: []workspace.Output{{
		Kind: workspace.Exclusive, InModule: true, Paths: []string{bindingsFile},
	}},
}

// Bindings regenerates commands.gen.go from the pinned cbomkit-theia.
//
// One method per subcommand. Its stale check fails when the pin moved and the
// bindings were not regenerated.
// +generate
func (m *CbomkitTheia) Bindings(
	ctx context.Context,
	ws *dagger.Workspace,
) (*dagger.Changeset, error) {
	file := cobragenerate.New().Commands(m.Ctr, path.Base(bin), "CbomkitTheia",
		cobragenerate.CobraGenerateCommandsOpts{Depth: bindingsDepth})

	return bindingsFiles.WithModuleFile(ctx, ws, bindingsFile, file)
}
