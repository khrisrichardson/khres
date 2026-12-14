// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/declared"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/dagger-validate/internal/dagger"
)

// claimsFiles is what Claims reads: every file, since a generator may claim
// any, and the modules, whose generators Dagger finds.
var claimsFiles = workspace.Files{Reads: workspace.AllFiles, Modules: true}

// Claims fails when two generators claim the same of a file.
//
// Each generator declares the files it writes in a workspace.Files, read from
// its module's source, and, of a file it shares with others, the part it
// owns. One that writes a file whole leaves none of it to another, and two
// that share a file own different parts of it, but for a normalizer's claim
// or a Cleanup, which yield to every other. Claims holds the declarations to
// that as the files stand, so the files generators settle on do not depend
// on which of them ran last.
// +check
func (*DaggerValidate) Claims(ctx context.Context, ws *dagger.Workspace) error {
	source := claimsFiles.Source(ws)

	generators, err := declared.Generators(ctx, source, claimsFiles.Artifacts(ws))
	if err != nil {
		return err
	}

	return generators.Conflicts(ctx, directory.Tree{Directory: source})
}
