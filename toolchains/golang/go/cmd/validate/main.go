// Package main is a Dagger module that checks the workspace's Go modules with
// the Go toolchain: their tests, with the race detector, and a reason beside
// every replace directive.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// GoValidate checks the workspace's Go modules with the Go toolchain.
type GoValidate struct{}

// testFiles is what Test reads: the Go packages, and whatever their tests
// open as they run, which may be any file.
var testFiles = workspace.Files{Reads: workspace.AllFiles}

// Test fails when a test fails in any Go module.
//
// The tests run with the race detector, and fuzz targets run their seed inputs.
// +check
func (*GoValidate) Test(ctx context.Context, ws *dagger.Workspace) error {
	src := testFiles.Source(ws)
	mods, err := workspace.GoModules(ctx, src)
	if err != nil {
		return err
	}
	return workspace.Each(ctx, mods, func(ctx context.Context, t workspace.GoModule) error {
		g := gotool.New(gotool.GolangOpts{Source: src}).WithWorkDir(t.Path)
		_, err := g.Test().Container().Sync(ctx)
		return workspace.Explain(err)
	})
}
