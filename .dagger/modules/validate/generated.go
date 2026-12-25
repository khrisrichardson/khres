// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/validate/internal/dagger"
	"dagger/validate/tool/modules"
)

// toolModulesGeneratedFiles is what ToolModulesGenerated reads: each tool module's
// record, which makes its directory a tool module, and the Go files.
var toolModulesGeneratedFiles = declaration.Files{
	Inputs: []string{"**/" + record.File, "**/*.go"},
}

// ToolModulesGenerated fails when a tool module holds Go that was not generated.
//
// A tool module is what generate writes from its record, tool.yaml: the
// CLI's commands and flags, its install, its bindings. A method written by
// hand beside them could not be written again with the rest, and its callers
// would call a surface no record describes. So every Go file of a tool module
// outside its internal directory must carry Go's generated header, read with
// go/ast.IsGenerated. What a caller needs beyond the generated surface lives
// with the caller, or in a library or module of its own.
//
// It fails too on a Go file generate/tools wrote where no record is, as when a
// tool.yaml was deleted or moved: nothing writes that module again, and no
// check that finds tool modules by their records sees it.
//
// Its receipt examines each Go file of both kinds, and finds each that was not
// generated, and each whose module has no record.
// +check
func (*Validate) ToolModulesGenerated(ctx context.Context, ws *dagger.Workspace) error {
	src := toolModulesGeneratedFiles.Source(ws)

	return keep(ctx, "validate tool-modules-generated", func(run *sarif.Run) error {
		examined, found, err := modules.NotGenerated(ctx, treedirectory.Tree{Directory: src})
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, examined...)
		judge(run, found)

		return nil
	})
}
