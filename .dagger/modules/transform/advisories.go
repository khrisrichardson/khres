// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"

	"dagger.io/dagger/core"

	"dagger/transform/internal/dagger"
)

// advisoriesFile is the known vulnerabilities of what the workspace pins, as
// of the revision of each database it names, which Floors applies.
const advisoriesFile = "advisories.json"

// advisoriesFiles is what Advisories reads, the files that pin what each
// registered source reads advisories of, as advisories.gen.go joins them, and
// writes: the advisories, in this module. It follows the network, so no change
// affects it.
var advisoriesFiles = declaration.Files{
	Inputs:  advisorySourceFiles,
	Network: true,
	Outputs: []declaration.Output{
		{Kind: declaration.Exclusive, InModule: true, Paths: []string{advisoriesFile}},
	},
}

// Advisories writes advisories.json, the workspace's known vulnerabilities.
//
// It writes one section for each source of advisories an ecosystem registers,
// keyed by the source's name: the advisories of every package the workspace
// pins in that ecosystem, from its database, with the database's revision,
// and what applying them offline needs. Its output follows the databases,
// not the tree, so a reconcile runs it only with --network, as the weekly
// upgrade does; the nightly run writes it too, and starts the upgrade when a
// fix it lists since raises a pin. Floors applies the file in every
// reconcile.
// +generate
// +cache="session"
func (*Transform) Advisories(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, advisoriesFiles, &cs, &err)

	contents, err := advisories.Write(ctx, fetch.RetryClient,
		directory.Tree{Directory: advisoriesFiles.Source(ws)})
	if err != nil {
		return nil, err
	}

	file := core.NewDirectory().WithNewFile(advisoriesFile, string(contents)).File(advisoriesFile)

	return advisoriesFiles.WithDaggerModuleFile(ctx, ws, advisoriesFile, file)
}
