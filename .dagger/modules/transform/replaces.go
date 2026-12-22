// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"path"
	"slices"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/transform/internal/dagger"
)

// replacesFiles is what Replaces reads, every go.mod, and writes: each one's
// replaces of the workspace's own modules by their directories.
var replacesFiles = declaration.Files{
	Inputs: []string{module.GoMods},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{module.GoMods}, Part: module.WorkspaceReplaces(),
	}},
}

// Replaces writes each go.mod's replaces of the workspace's own modules.
//
// The workspace's modules are not published, and Go reads no replace but the
// main module's, so each module replaces every workspace module it builds
// with by its directory: those it requires, and those they require in turn.
//
// Its stale check fails when a go.mod's replaces are not those its
// requirements give.
// +generate
func (*Transform) Replaces(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, replacesFiles, &cs, &err)

	source := replacesFiles.Source(ws)

	mods, err := module.GoModContents(ctx, source)
	if err != nil {
		return nil, err
	}

	out := source

	for _, dir := range slices.Sorted(maps.Keys(mods)) {
		replaces, err := module.ReplacesFor(dir, mods)
		if err != nil {
			return nil, err
		}

		if after := module.WithReplaces(mods[dir], replaces); after != mods[dir] {
			out = out.WithNewFile(path.Join(dir, "go.mod"), after)
		}
	}

	return out.Changes(source).Sync(ctx)
}
