// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package inventory writes the workspace's bill of materials of what it pins,
// for the module's Inventory generator, from any tree.
package inventory

import (
	"context"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/inventory"
)

const (
	// File is the workspace's bill of materials of what it pins.
	File = "pins.json"
	// workspaceName is what that bill names the workspace.
	workspaceName = "github.com/khrisrichardson/khres"
)

// Files is what Generator reads, every file that may hold a marked pin and
// dagger.toml, and writes: the one bill of materials.
var Files = declaration.Files{
	Inputs: slices.Concat([]string{declaration.Config}, khrespins.MarkedPatterns),
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{File},
	}},
}

// Generator is the generator of the workspace's bill of materials.
var Generator = &checks.Generator{
	Name:  "generate/inventory",
	Files: model.Files(Files),
	Edits: func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		return Edits(ctx, place.Tree)
	},
}

// Edits returns the edit that writes File in t, the workspace, from its marked
// pins and its dagger.toml.
func Edits(ctx context.Context, t tree.Tree) (tree.Edits, error) {
	marked, err := khrespins.Marked(ctx, t)
	if err != nil {
		return nil, err
	}

	config, err := t.Contents(ctx, model.Config)
	if err != nil {
		return nil, err
	}

	modules, err := daggertoml.Elsewhere(config)
	if err != nil {
		return nil, err
	}

	bom, err := inventory.BOM(workspaceName, marked, modules)
	if err != nil {
		return nil, err
	}

	contents, err := inventory.Marshal(bom)
	if err != nil {
		return nil, err
	}

	return tree.Edits{tree.Write(File, contents)}, nil
}
