// Package main is a Dagger module that formats the workspace's TOML with dprint.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter"

	"dagger/dprint-transform/internal/dagger"
	"dagger/dprint-transform/internal/dagger/clients/dprint"
)

// DprintTransform formats the workspace's TOML with dprint.
type DprintTransform struct{}

const (
	// tomls matches the TOML files.
	tomls = "**/*.toml"
	// tomlPlugin is where the dprint module installs dprint's plugin for TOML. dprint
	// reads it from there, so it downloads none.
	tomlPlugin = "/opt/dprint/node_modules/@dprint/toml/plugin.wasm"
)

// formatFiles is what Format reads and lays out: the TOML files. It also reads
// .gitattributes, which says which are generated, and dprint's configuration, by each
// name dprint finds it by.
var formatFiles = declaration.Files{
	Inputs: []string{
		declaration.AttributesFiles, tomls, "**/dprint.json*", "**/.dprint.json*",
	},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{tomls}, Part: declaration.Layout(),
	}},
}

// Format formats every hand-written TOML file with dprint.
//
// It fails when dprint's configuration has a setting dprint does not know, and when the
// workspace holds no hand-written TOML file. Its stale check fails when a file is not
// formatted.
// +generate
func (*DprintTransform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	source := formatFiles.Source(ws)

	files, err := formatter.Generator("format").
		Authored(ctx, source, "hand-written TOML file", tomls)
	if err != nil {
		return nil, err
	}

	return dprint.New(dprint.DprintOpts{
		Source: source, Args: append([]string{"fmt", "--plugins", tomlPlugin, "--"}, files...),
	}).Changes(), nil
}
