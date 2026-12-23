// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directory adapts the discovery package to Dagger, so the engine's
// model of discovery reads Dagger's trees without importing Dagger itself:
// Resolved reads the workspace through a Files with what each Discovery it
// reads finds in place of its stand-in, each Discovery reading Dagger's
// Directory through tree/directory.
//
// It rests on declaration and its model, discovery, tree and tree/directory.
package directory

import (
	"context"
	"maps"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// Resolved returns the files of ws that f reads or writes, as Source does,
// with what each Discovery it reads finds in place of its stand-in. Of each
// file a Discovery with Holds finds, it holds only that part, unless f reads
// the file whole through another pattern.
func Resolved(
	ctx context.Context, ws *core.Workspace, f declaration.Files,
) (*core.Directory, error) {
	found, held, err := discovery.Resolve(ctx, model.Files(f), func(read model.Files) tree.Tree {
		return treedirectory.Tree{Directory: declaration.Files(read).Source(ws)}
	})
	if err != nil {
		return nil, err
	}

	whole := declaration.Files(found)
	if len(held) == 0 {
		return whole.Source(ws), nil
	}

	files := slices.Sorted(maps.Keys(held))

	src := declaration.Files{Inputs: files}.Source(ws)
	for _, file := range files {
		src = src.WithNewFile(file, held[file])
	}

	if len(whole.Read()) == 0 {
		return src, nil
	}

	return src.WithDirectory(".", whole.Source(ws)), nil
}
