// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/validate/frameworks"
	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/generate"
)

// frameworksFiles is what Frameworks reads: each tool module's record, and the
// pinned.go beside it that pins the version whose imports it reads.
var frameworksFiles = declaration.Files{Inputs: frameworks.Inputs}

// Frameworks fails when a tool module's record names a framework its CLI does not use.
//
// It fails too when it could not read a record or the CLI's imports.
//
// generate tool finds a CLI's framework from what the CLI's own
// packages import, cobra, kingpin, kong or none of them, and records it in the module's
// tool.yaml, from which the module's bindings are written. A later release
// can change framework, and the pin transformers move the version the module
// installs without writing it again, so this has the generate module read the
// imports again, at the version pinned.go pins.
// +check
func (*Validate) Frameworks(ctx context.Context, ws *dagger.Workspace) error {
	src := frameworksFiles.Source(ws)

	return keep(ctx, frameworks.Check.Name, func(run *sarif.Run) error {
		judgment, err := frameworks.Judge(ctx, treedirectory.Tree{Directory: src},
			func(ctx context.Context, module string) (string, error) {
				return generate.New().Framework(ctx, src, module)
			})
		if err != nil {
			return err
		}

		judgment.Record(run)

		return nil
	})
}
