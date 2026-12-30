// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/elsewhere"
	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/generate"
)

// elsewhereFiles is what Elsewhere reads: each tool module's record, and the
// pinned.go beside it that pins the package it installs.
var elsewhereFiles = declaration.Files{Inputs: elsewhere.Inputs}

// Elsewhere fails when a tool module builds another release for macOS than it installs on Linux.
//
// It fails too when it could not read a record or a pin.
//
// Wolfi has packages for Linux alone, so a module that installs one can also build the
// same release from source, for a host that runs macOS. The package's pin in
// pinned.go is the one that moves, and generate/installs writes the source of that
// release in the module's tool.yaml. So a pin that moved without it leaves two hosts
// with two versions of one CLI, which this finds with no network.
//
// Its receipt examines each tool module's record, and finds each whose build is of
// another release than its pin names, or is asked for and not written yet.
// +check
func (*Validate) Elsewhere(ctx context.Context, ws *dagger.Workspace) error {
	src, check := elsewhereFiles.Source(ws), *elsewhere.Check

	// The generate module, which it needs, is here.
	check.Needs = ""
	check.Judge = func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		return elsewhere.Judge(ctx, place.Tree,
			func(ctx context.Context, module string) (string, error) {
				return generate.New().PinnedRelease(ctx, src, module)
			})
	}

	return verdict(ctx, &check, src)
}
