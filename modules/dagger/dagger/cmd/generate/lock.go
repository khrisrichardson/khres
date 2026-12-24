// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/dagger-generate/internal/dagger"
)

// lockFile is the file Dagger records its own resolutions in.
const lockFile = "dagger.lock"

// lockFiles is what Lock reads, the workspace's modules and what they resolve,
// and writes: the lock file. It follows the network, so no change wakes it.
var lockFiles = declaration.Files{
	Inputs:        declaration.AllFiles,
	DaggerModules: true,
	Network:       true,
	Outputs: []declaration.Output{
		{Kind: declaration.Exclusive, Paths: []string{lockFile}},
	},
}

// Lock moves dagger.lock to the newest of what it records.
//
// dagger.lock holds what Dagger resolves for itself, such as the commit a
// module's version names, so what it holds moves in a reviewed change. Its
// output follows what each source resolves to now, not the tree.
// +generate
// +cache="session"
func (*DaggerGenerate) Lock(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, lockFiles, &cs, &err)

	source := lockFiles.Source(ws)
	lock := lockFiles.WithUpdatedLock(ws, core.WorkspaceWithUpdatedLockOpts{NoGenerate: true}).
		File(lockFile)

	return source.WithFile(lockFile, lock).Changes(source), nil
}
