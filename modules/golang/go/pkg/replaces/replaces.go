// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package replaces writes the replaces of a repository's own Go modules, from
// any tree. The modules are not published, and Go reads no replace but the main
// module's, so each go.mod replaces every other module it builds with by its
// directory.
package replaces

import (
	"context"
	"maps"
	"path"
	"slices"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/registration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Files is what Edits reads, every go.mod and the imports of every Go file, and
// writes: each go.mod's replaces of the repository's own modules by their
// directories.
var Files = declaration.Files{
	Inputs: []string{module.GoMods, module.GoSources},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{module.GoMods}, Part: module.WorkspaceReplaces(),
	}},
}

// Edits returns the edits that give each go.mod of source its replaces: the
// modules of source it requires or its packages import, and those they do in
// turn. An import comes before its requirement, which go mod tidy adds only
// once the replace is there.
func Edits(ctx context.Context, source tree.Tree) (tree.Edits, error) {
	mods, err := module.GoModContentsIn(ctx, source)
	if err != nil {
		return nil, err
	}

	unrequired, err := registration.Unrequired(ctx, source)
	if err != nil {
		return nil, err
	}

	var edits tree.Edits

	for _, dir := range slices.Sorted(maps.Keys(mods)) {
		replaces, err := module.ReplacesWith(dir, mods, unrequired)
		if err != nil {
			return nil, err
		}

		if after := module.WithReplaces(mods[dir], replaces); after != mods[dir] {
			edits = append(edits, tree.Write(path.Join(dir, "go.mod"), after))
		}
	}

	return edits, nil
}
