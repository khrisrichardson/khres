// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/transform/internal/dagger"
	"dagger/transform/registrations"
)

// registrationsFiles is what Registrations reads, the workspace's Go files and
// modules, and writes: the registrations file of each module that reads the
// declarations, which no other generator writes.
var registrationsFiles = declaration.Files{
	Inputs: registrations.Inputs,
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive,
		Paths: []string{
			"**/" + registrations.File, "**/" + registrations.LookupsFile,
			"**/" + registrations.AdvisorySourcesFile,
		},
	}},
}

// Registrations writes the one list of packages that register with the engine.
//
// It writes the list in each Dagger module of this workspace that reads the
// declarations of every module.
//
// A program has what a package registers only when it imports the package, so a
// program that reads every module's declarations, as the reconcile does,
// imports every package that registers a stand-in, a kind of part, an SDK or
// the order of a pin's values. Registrations finds those packages, the Go
// packages whose init calls a registry's function, and writes
// registrations.gen.go, which imports each for its init, in each Dagger module
// whose package, or a package it imports, calls a function that reads the
// declarations. A new registrant reaches every reader with no edit, and no two
// readers' lists can differ, since each is the same file. A library or engine
// module never reads them: one that does fails the generator, which names it,
// since the registrants are this workspace's, not the module's. It may read the
// two registries below, whose registrants others get with it, but fails when one
// of those is a package of this workspace alone.
//
// In each module that looks up pins at their sources, as Apply does, it writes
// lookups.gen.go the same way, which imports each package that registers how. A
// reader of the declarations asks no source, so its list has none of them.
//
// In each module that writes or applies the advisories, it writes
// advisories.gen.go the same way: it imports each package that registers a
// source of advisories, and joins the variables in which each states the
// files it pins and what it raises, so the declarations of the generators
// that write and apply the advisories name no ecosystem.
// +generate
func (*Transform) Registrations(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, registrationsFiles, &cs, &err)

	source := registrationsFiles.Source(ws)

	edits, err := registrations.Edits(ctx, directory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	return directory.Edit(ctx, source, edits)
}
