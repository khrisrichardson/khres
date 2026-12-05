// Package main is a Dagger module that runs golangci-lint in every Go module of
// the workspace, with the workspace's configuration.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"slices"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/golangci-lint-validate/internal/dagger"
	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

// GolangciLintValidate lints the workspace's Go modules.
type GolangciLintValidate struct{}

// lintFiles is what Lint reads: the Go packages, and golangci-lint's
// configuration.
var lintFiles = workspace.Files{
	Reads: slices.Concat(workspace.GoPackages, []string{".golangci.yml"}),
}

// Lint fails when golangci-lint reports anything in any Go module.
//
// It runs with the workspace's .golangci.yml, and nothing is capped.
// +check
func (*GolangciLintValidate) Lint(ctx context.Context, ws *dagger.Workspace) error {
	src, err := lintFiles.Resolved(ctx, ws)
	if err != nil {
		return err
	}
	mods, err := workspace.GoModules(ctx, src)
	if err != nil {
		return err
	}
	return workspace.Each(ctx, mods, func(ctx context.Context, t workspace.GoModule) error {
		_, err := golangcilint.New(golangcilint.GolangciLintOpts{
			Source: src,
			Path:   t.Path,
		}).Run().Stdout(ctx)
		return workspace.Explain(err)
	})
}
