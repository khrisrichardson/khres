// Package main is a Dagger module that formats the workspace's Go with gofumpt.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter"

	"dagger/gofumpt-transform/internal/dagger"
	"dagger/gofumpt-transform/internal/dagger/clients/gofumpt"
)

// GofumptTransform formats the workspace's Go with gofumpt.
type GofumptTransform struct{}

// formatFiles is what Format reads and lays out: the Go files. It also reads
// .gitattributes, which says which are generated, and each go.mod, where
// gofumpt finds a file's module path and Go version.
var formatFiles = declaration.Files{
	Inputs: []string{declaration.AttributesFiles, module.GoSources, module.GoMods},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{module.GoSources}, Part: declaration.Layout(),
	}},
}

// Format formats every hand-written Go file with gofumpt, the stricter gofmt.
//
// Its stale check fails when a file is not formatted. It fails when the
// workspace holds no hand-written Go file.
// +generate
func (*GofumptTransform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	source := formatFiles.Source(ws)

	files, err := formatter.Generator("format").
		Authored(ctx, source, "hand-written Go file", module.GoSources)
	if err != nil {
		return nil, err
	}

	return gofumpt.New(gofumpt.GofumptOpts{
		Source: source, Args: append([]string{"-w"}, files...),
	}).Changes(), nil
}
