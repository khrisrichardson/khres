// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/generate/installs"
	"dagger/generate/internal/dagger"
	"dagger/generate/pins"
)

// pinsFiles is what Pins reads, each env.yaml and the go.mod and
// dagger-module.toml beside it, and writes: the Go files beside each env.yaml
// of a Go module.
var pinsFiles = declaration.Files{
	Inputs: []string{"**/" + installs.EnvFile, "**/" + goModFile, "**/" + manifest.File},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Beside: "**/" + installs.EnvFile,
		Paths: []string{pins.File, pins.LockFile},
	}},
}

// Pins writes each module's pins as Go, from its env.yaml.
//
// A module reads what its env.yaml pins, such as the version of the tool it
// installs, from the pins.gen.go Pins writes beside it, not by parsing env.yaml
// when it runs: pinned returns what a setter writes, pinnedDigest the tag and
// digest of a release asset or an image, pinnedCommit the tag and commit of a
// Git pin, and wolfiPackages the Wolfi packages, as apk add takes them. So a
// module imports no package to read its own pins. The pin transformers move
// env.yaml, and Pins writes the file again in the same reconcile; its stale
// check fails when a pin moved and the file did not.
//
// Beside the env.yaml of each Dagger module, it writes lock.gen.go, with
// wolfiLock, the lock for the wolfi module to install wolfiPackages from, and,
// when env.yaml pins Wolfi packages, the module's WolfiLock generator, which
// writes that lock; with none, wolfiLock returns no lock. A module whose
// env.yaml pins wolfi-base provides the image, and locks its own packages.
// +generate
func (*Generate) Pins(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, pinsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, pinsFiles)
	if err != nil {
		return nil, err
	}

	edits, err := pins.Edits(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, src, edits)
}
