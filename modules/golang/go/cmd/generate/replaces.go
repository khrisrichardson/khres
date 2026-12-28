// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/replaces"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/go-generate/internal/dagger"
)

// replacesFiles is what Replaces reads and writes.
var replacesFiles = replaces.Files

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

	edits, err := replaces.Edits(ctx, directory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	return directory.Edit(ctx, source, edits)
}
