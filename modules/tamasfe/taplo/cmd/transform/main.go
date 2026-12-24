// Package main is a Dagger module that formats the workspace's TOML with taplo.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter"

	"dagger/taplo-transform/internal/dagger"
	"dagger/taplo-transform/internal/dagger/clients/taplo"
)

// TaploTransform formats the workspace's TOML with taplo.
type TaploTransform struct{}

// tomls matches the TOML files, taplo's own configuration among them.
const tomls = "**/*.toml"

// formatFiles is what Format reads and lays out: the TOML files. It also reads
// .gitattributes, which says which are generated.
var formatFiles = declaration.Files{
	Inputs: []string{declaration.AttributesFiles, tomls},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{tomls}, Part: declaration.Layout(),
	}},
}

// Format formats every hand-written TOML file with taplo.
//
// It fails when taplo would ignore part of its configuration, so no file is
// formatted with settings nobody chose, and when the workspace holds no
// hand-written TOML file. Its stale check fails when a file is not formatted.
// +generate
func (*TaploTransform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	source := formatFiles.Source(ws)

	files, err := formatter.Generator("format").
		Authored(ctx, source, "hand-written TOML file", tomls)
	if err != nil {
		return nil, err
	}

	if err := configured(ctx, source); err != nil {
		return nil, err
	}

	return taplo.New(taplo.TaploOpts{
		Source: source, Args: append([]string{"--colors", "never", "fmt"}, files...),
	}).Changes(), nil
}
