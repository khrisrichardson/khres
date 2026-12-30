// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy/limits"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/pins/behind"
	"dagger/pins/internal/dagger"
)

// serverVersionsFiles is what ServerVersions reads, the pins, the go.mod files and the
// update policy, and writes: a region of the policy.
var serverVersionsFiles = declaration.Files{
	Inputs: slices.Concat(khrespins.MarkedPatterns, requirements.Patterns,
		[]string{policy.File, declaration.AttributesFiles}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{policy.File},
		Part: declaration.LineCommentRegions(limits.CommentPrefix, behind.Region),
	}},
}

// ServerVersions keeps each client library at or behind the server that the workspace pins.
//
// The clients setting names the Go modules that are clients, and the pin of their server.
// For each go.mod that requires one, indirectly too, it writes a rule into
// update-policy.yaml, between the lines "# BEGIN pins/server-versions" and "# END
// pins/server-versions", which stand after the last rule someone wrote. The rule's range
// ends at the server's version, so a client waits for its server, and a server that moves
// takes the range with it.
//
// It only narrows what a client may move to: one that no earlier rule names is held to
// patches, its fixes too, so write a rule before the region for one that may move up to its
// server's version. It fails for a statement of the setting that names no client, no server or
// a file without a pin, for a server at two versions, and for a later rule that would undo
// its own. Without the setting it changes nothing. Update-policy finds a client that is
// ahead already.
// +generate
func (p *Pins) ServerVersions(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, serverVersionsFiles, &cs, &err)

	source, err := directory.Resolved(ctx, ws, serverVersionsFiles)
	if err != nil {
		return nil, err
	}

	edits, err := behind.Rules(ctx, treedirectory.Tree{Directory: source}, p.Clients)
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, source, edits)
}
