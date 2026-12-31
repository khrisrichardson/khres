// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/vuln-transform/internal/dagger"
	vulnvalidate "dagger/vuln-transform/internal/dagger/clients/vuln-validate"
)

// acceptedFiles is what Accepted reads: the pins, which name the binaries and crates,
// the npm tools' locks, the registries that .npmrc files and the update policy name,
// since no public database is to be asked about a package of another one, the OpenVEX
// documents, wherever the workspace keeps them, and the vulnerability databases, which
// change with no change here; and what it writes: the statements of each OpenVEX
// document, which it finds among the JSON files by their @context, of those that
// name it as their tooling. A change to the pins
// or the locks wakes it, so an upgrade, or any change that moves a pin, drops what the
// new versions no longer need accepted.
var acceptedFiles = declaration.Files{
	Inputs: []string{
		pins.MarkedFiles, "**/package-lock.json", "**/.npmrc", policy.File, vex.Documents,
	},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/*.json"}, Part: vex.Statements(),
	}},
	Network:  true,
	OnChange: true,
}

// Accepted drops from the OpenVEX documents what no longer needs accepting.
//
// It changes a document only when its tooling field names vuln-transform/accepted. Any other,
// such as one published with a release, is left as it is.
//
// vuln-validate's Pruned scans what the workspace pins as its binaries and
// crates checks do, and the npm tools' locks as its npm check does, and drops
// a binary from a not_affected statement once no binary reaches its
// vulnerability or a tagged release fixes it, a crate or npm tool once its
// locked dependencies no longer have it, and a statement left with no
// product. Those checks fail on such a statement;
// the networked reconcile of the weekly upgrade runs this, so the list never
// outlives its findings. It never adds a statement: accepting a vulnerability
// takes a person, and a reason.
// +generate
func (v *VulnTransform) Accepted(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, acceptedFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, acceptedFiles)
	if err != nil {
		return nil, err
	}

	return vulnvalidate.New(vulnvalidate.VulnValidateOpts{Database: v.Database}).Pruned(src), nil
}
