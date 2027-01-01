// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/addresses"
	"dagger/validate/internal/dagger"
)

// hostnamesFiles is what Hostnames reads: the Go files.
var hostnamesFiles = declaration.Files{Inputs: addresses.Inputs}

// Hostnames fails when a Go file names a public package host that another file declares.
//
// It fails too when an exception to that is no longer needed, and when a file could not
// be read as Go.
//
// A workspace may name a mirror of the hosts that packages and advisories come from. Code
// that has a host's name in a string of its own can ask that host whatever the workspace
// says, which shows only where the public host can't be reached. So one file declares
// them, khres/pkg/pins/hosts, and the few that name one by themselves are listed. A
// comment may name any, and so may a test. A host in a file of another language is not
// found.
//
// Its receipt examines each Go file that has a host's name in it, and finds each that may
// not, and each exception whose file names its host no more.
// +check
func (*Validate) Hostnames(ctx context.Context, ws *dagger.Workspace) error {
	return verdict(ctx, addresses.Check, hostnamesFiles.Source(ws))
}
