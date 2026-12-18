// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/vuln-transform/internal/dagger"
	vulnvalidate "dagger/vuln-transform/internal/dagger/clients/vuln-validate"
)

// acceptedFile is the list of accepted vulnerabilities vuln-validate reads.
const acceptedFile = "modules/golang/vuln/accepted.yaml"

// acceptedFiles is what Accepted reads: the pins, which name the binaries and
// crates, the npm tools' locks, and the vulnerability databases, which change
// with no change here; and what it writes: the entries of accepted.yaml. A
// change to the pins or the locks wakes it, so an upgrade, or any change
// that moves a pin, drops what the new versions no longer need accepted.
var acceptedFiles = declaration.Files{
	Inputs: []string{pins.Files, "**/package-lock.json"},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{acceptedFile}, Part: declaration.Field("accepted"),
	}},
	Network:     true,
	ChangeWakes: true,
}

// Accepted drops from accepted.yaml what no longer needs accepting.
//
// vuln-validate's Pruned scans what the workspace pins as its binaries and
// crates checks do, and the npm tools' locks as its npm check does, and drops
// a binary's entry once no binary reaches its vulnerability or a tagged
// release fixes it, and a crate's or npm tool's ID once its locked
// dependencies no longer have it. Those checks fail on such an entry;
// the networked reconcile of the weekly upgrade runs this, so the list never
// outlives its findings. It never adds an entry: accepting a vulnerability
// takes a person, and a reason.
// +generate
func (*VulnTransform) Accepted(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, acceptedFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, acceptedFiles)
	if err != nil {
		return nil, err
	}

	pruned, err := vulnvalidate.New().Pruned(ctx, src)
	if err != nil {
		return nil, err
	}

	return src.WithNewFile(acceptedFile, pruned).Changes(src), nil
}
