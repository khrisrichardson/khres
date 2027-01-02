// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/documented"
	"dagger/validate/internal/dagger"
)

// documentedInstallsFiles is what DocumentedInstalls reads: the Markdown files.
var documentedInstallsFiles = declaration.Files{Inputs: documented.Inputs}

// DocumentedInstalls fails when a Markdown file shows how to install a module with no commit.
//
// A module is pinned by a commit. Whoever copies an install without one follows the main
// branch, and gets each change on the day it lands. It reads the source of a dagger.toml's
// module that is one of this repository, and what dagger install is given. Each has to end in
// a full commit or in a variable for one. A module in the workspace itself has none.
//
// Its receipt examines each Markdown file that shows an install, and finds each with none,
// with its line.
// +check
func (*Validate) DocumentedInstalls(ctx context.Context, ws *dagger.Workspace) error {
	return verdict(ctx, documented.Check, documentedInstallsFiles.Source(ws))
}
