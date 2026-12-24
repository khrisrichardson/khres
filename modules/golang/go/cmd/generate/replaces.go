// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"path"
	"slices"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/registration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/go-generate/internal/dagger"
)

// replacesFiles is what Replaces reads, every go.mod and the imports of every Go
// file, and writes: each go.mod's replaces of the repository's own modules by
// their directories.
var replacesFiles = declaration.Files{
	Inputs: []string{gomodule.GoMods, gomodule.GoSources},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{gomodule.GoMods}, Part: gomodule.WorkspaceReplaces(),
	}},
}

// Replaces writes each go.mod's replaces of the repository's own modules.
//
// The repository's modules are not published, and Go reads no replace but the
// main module's, so each module replaces every other one it builds with by its
// directory: those it requires or its packages import, and those they do in
// turn. An import comes before its requirement, which go mod tidy adds only
// once the replace is there.
//
// Its stale check fails when a go.mod's replaces are not those its
// requirements and imports give.
// +generate
func (*GoGenerate) Replaces(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, replacesFiles, &cs, &err)

	source := replacesFiles.Source(ws)

	mods, err := gomodule.GoModContents(ctx, source)
	if err != nil {
		return nil, err
	}

	unrequired, err := registration.Unrequired(ctx, directory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	out := source

	for _, dir := range slices.Sorted(maps.Keys(mods)) {
		replaces, err := gomodule.ReplacesWith(dir, mods, unrequired)
		if err != nil {
			return nil, err
		}

		if after := gomodule.WithReplaces(mods[dir], replaces); after != mods[dir] {
			out = out.WithNewFile(path.Join(dir, goModFile), after)
		}
	}

	return out.Changes(source).Sync(ctx)
}
