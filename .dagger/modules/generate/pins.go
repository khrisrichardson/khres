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

// Pins lists what each module's pinned.go pins, and writes its lock generator.
//
// A module pins its tools as Go constants in its pinned.go, which the pin
// transformers move, and its code reads them as they are. Beside the pinned.go
// of each Dagger module, Pins writes lock.gen.go, which lists what it pins by
// name: the Wolfi packages, as wolfiPackages, as apk add takes them, and the
// release assets a tool module installs, as releaseAssets.
//
// lock.gen.go also has wolfiLock, the lock for the wolfi module to install
// wolfiPackages from, and, when the module pins Wolfi packages, its WolfiLock
// generator, which writes that lock; with none, wolfiLock returns no lock. The
// module that pins wolfi-base provides the image, and locks its own packages,
// so it gets neither.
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
