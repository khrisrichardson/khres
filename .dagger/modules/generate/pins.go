// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/generate/internal/dagger"
	"dagger/generate/pins"
)

// pinsFiles is what Pins reads and writes.
var pinsFiles = pins.Files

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
// A module that pins its tools in a pinned.go instead reads its constants as they
// are, and gets no pins.gen.go.
//
// Beside the env.yaml or pinned.go of each Dagger module, it writes lock.gen.go, with
// wolfiLock, the lock for the wolfi module to install wolfiPackages from, and,
// when the module pins Wolfi packages, its WolfiLock generator, which
// writes that lock; with none, wolfiLock returns no lock. The module that
// pins wolfi-base provides the image, and locks its own packages, so it gets
// neither. For a pinned.go, lock.gen.go also lists what it pins by name: the
// Wolfi packages, as wolfiPackages, and the release assets a tool module
// installs, as releaseAssets.
// +generate
func (*Generate) Pins(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, pinsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, pinsFiles)
	if err != nil {
		return nil, err
	}

	return edited(ctx, pins.Generator, src, nil)
}
