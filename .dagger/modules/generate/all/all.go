// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package all lists this module's generators as values, for what runs them without
// Dagger. One that needs Dagger is here too, and says what for.
package all

import (
	"context"
	"io/fs"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"

	"dagger/generate/engine"
	"dagger/generate/flags"
	"dagger/generate/inventory"
	"dagger/generate/pins"
)

// Generators returns each generator.
func Generators() []*checks.Generator {
	return []*checks.Generator{
		engine.Generator,
		flags.Generator(source),
		{Name: "generate/installs", Needs: "Dagger's containers, which build the CLIs it scans"},
		inventory.Generator,
		pins.Generator,
		{Name: "generate/tools", Needs: "Dagger's containers, which tidy a new module"},
	}
}

// source is the flags.Source that fetches a release from Dagger's repository itself.
func source(ctx context.Context, release string, program tree.Edit) (fs.FS, error) {
	dagger, err := checkout.Tag(ctx, flags.Repository, release)
	if err != nil {
		return nil, err
	}

	with, err := tree.Edits{program}.Diff(dagger)

	return with.To, err
}
