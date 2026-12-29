// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/private"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/go-generate/internal/dagger"
)

// tidyFiles is what Tidy reads, the Go packages and the dagger.toml that names
// the Dagger modules it leaves out, and writes: what go mod tidy derives in
// each module. The module proxy serves a version as it was first published, so
// only a change here changes what it writes.
var tidyFiles = declaration.Files{
	Inputs: slices.Concat(gomodule.PackageFiles, []string{declaration.Config, private.File}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: gomodule.GoModFiles, Part: gomodule.Tidy(),
	}},
}

// Tidy runs go mod tidy in every Go module that is not a Dagger module.
//
// go-sdk/generate tidies the Dagger modules. Each module then requires what its
// packages import, and what the modules it replaces import, with their
// checksums.
//
// Its stale check fails when a go.mod or go.sum is not what tidying writes.
// +generate
func (g *GoGenerate) Tidy(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, tidyFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, tidyFiles)
	if err != nil {
		return nil, err
	}

	mods, err := gomodule.GoModules(ctx, src)
	if err != nil {
		return nil, err
	}

	daggerModules, err := daggertoml.ModuleDirs(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	mods = slices.DeleteFunc(mods, func(m gomodule.GoModule) bool {
		return slices.Contains(daggerModules, m.Path)
	})

	golang, err := g.toolchain(ctx, src)
	if err != nil {
		return nil, err
	}

	return gomodule.EachChange(ctx, src, mods,
		func(_ context.Context, m gomodule.GoModule) (*dagger.Changeset, error) {
			return golang(src).WithWorkDir(m.Path).
				Mod().Tidy().Changes(), nil
		})
}
