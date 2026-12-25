// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/transform/attributes"
	"dagger/transform/internal/dagger"
)

// attributesFiles is what Attributes reads, every file, since an entry kept by
// hand may name any, and the modules, whose generators Dagger finds, and what
// it writes: its region of the root .gitattributes.
var attributesFiles = declaration.Files{
	Inputs:        declaration.AllFiles,
	DaggerModules: true,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{declaration.Attributes},
		Part: declaration.LineCommentRegions(attributes.CommentPrefix, attributes.Region),
	}},
}

// Attributes marks in .gitattributes each file a generator writes whole.
//
// It reads what every generator declares it writes, as the reconcile reads it,
// and writes the region of the root .gitattributes between # BEGIN generated
// and # END generated: each file an Exclusive output of a generator names,
// under a comment that names the generator, marked linguist-generated and
// merge=generated. So a new generator's files are marked once it is
// registered. An output that writes a .gitattributes of its own, as
// generate/tools does in each tool module, marks its files
// there. It fails on an entry kept by hand outside the region that marks a
// file no generator declares it writes, naming it, and on a .gitattributes
// that holds no region. Its stale check fails when the region no longer
// matches what the generators declare.
// +generate
func (*Transform) Attributes(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, attributesFiles, &cs, &err)

	source := attributesFiles.Source(ws)

	generators, err := directory.Generators(ctx, source, attributesFiles.Artifacts(ws))
	if err != nil {
		return nil, err
	}

	edits, err := attributes.Edits(ctx, treedirectory.Tree{Directory: source}, generators)
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, source, edits)
}
