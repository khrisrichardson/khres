// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"

	"dagger/reconcile/internal/dagger"
)

// conflictsFiles is what Conflicts reads: every file, since a generator may
// own any, and the modules, whose generators Dagger finds.
var conflictsFiles = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Conflicts fails when two generators own the same of a file.
//
// Each generator declares the files it writes in a declaration.Files, read from
// its module's source, and, of a file it shares with others, the part it
// owns. One that writes a file whole leaves none of it to another, and two
// that share a file own different parts of it, but for a normalizer's output
// or a Cleanup, which yield to every other. Conflicts holds the declarations to
// that as the files stand, so the files generators settle on do not depend
// on which of them ran last. It reads the declarations with every package
// that registers a kind of part or a stand-in imported, as the registrations
// this module imports name them.
// +check
func (*Reconcile) Conflicts(ctx context.Context, ws *dagger.Workspace) error {
	source := conflictsFiles.Source(ws)

	generators, err := directory.Generators(ctx, source, conflictsFiles.Artifacts(ws))
	if err != nil {
		return err
	}

	return generators.Conflicts(ctx, treedirectory.Tree{Directory: source})
}
