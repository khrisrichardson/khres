// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/private"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/go-generate/internal/dagger"
)

// fixFiles is what Fix reads, the Go packages, and writes: what go fix
// rewrites, which it claims as a formatter claims a layout. go fix rewrites
// from the code and the go directive alone, so only a change here changes
// what it writes.
var fixFiles = declaration.Files{
	Inputs: slices.Concat(gomodule.PackageFiles, []string{private.File}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{gomodule.GoSources}, Part: declaration.Layout(),
	}},
}

// Fix runs go fix in every Go module.
//
// go fix rewrites code to the idioms the module's go directive allows, such as
// maps.Copy for a loop that copies a map, keeping what the code does.
//
// Its stale check fails when go fix would still rewrite a Go file.
// +generate
func (g *GoGenerate) Fix(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, fixFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, fixFiles)
	if err != nil {
		return nil, err
	}

	mods, err := gomodule.GoModules(ctx, src)
	if err != nil {
		return nil, err
	}

	golang, err := g.toolchain(ctx, src)
	if err != nil {
		return nil, err
	}

	return gomodule.EachChange(ctx, src, mods,
		func(_ context.Context, m gomodule.GoModule) (*dagger.Changeset, error) {
			return golang(src).WithWorkDir(m.Path).
				Fix().WithExec([]string{"./..."}).Changes(), nil
		})
}
