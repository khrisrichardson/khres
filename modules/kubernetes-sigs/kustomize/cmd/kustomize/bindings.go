// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/kustomize/internal/dagger"
	cobragenerate "dagger/kustomize/internal/dagger/clients/cobra-generate"
)

// bindingsFile is the file Bindings writes.
const bindingsFile = "commands.gen.go"

// bindingsFiles is what Bindings writes, bindingsFile, which it derives from
// the pinned kustomize rather than from the workspace.
var bindingsFiles = declaration.Files{
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, InModule: true, Paths: []string{bindingsFile},
	}},
}

// Bindings regenerates commands.gen.go from the pinned kustomize.
//
// One method per subcommand. Its stale check fails when the pin moved and the
// bindings were not regenerated.
// +generate
func (m *Kustomize) Bindings(
	ctx context.Context,
	ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, bindingsFiles, &cs, &err)

	commands := cobragenerate.New().Commands(m.Ctr, "kustomize", "Kustomize")

	return bindingsFiles.WithDaggerModuleFile(ctx, ws, bindingsFile, commands)
}
