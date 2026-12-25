// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"

	"dagger/generate/internal/dagger"
)

// edited returns the change g makes to src, the files its Files name. runner runs its
// tools, and is nil for one that runs none.
func edited(
	ctx context.Context, g *checks.Generator, src *dagger.Directory, runner command.Runner,
) (*dagger.Changeset, error) {
	edits, err := g.EditsIn(ctx, checks.Place{
		Tree: directory.Tree{Directory: src}, Runner: runner,
	})
	if err != nil {
		return nil, err
	}

	return directory.Edit(ctx, src, edits)
}
