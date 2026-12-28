// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/internal/dagger"
	"dagger/validate/tool/modules"
)

// toolModulesGeneratedFiles is what ToolModulesGenerated reads: each tool module's
// record, which makes its directory a tool module, and the Go files.
var toolModulesGeneratedFiles = declaration.Files{Inputs: modules.Inputs}

// ToolModulesGenerated fails when a tool module holds Go that was not generated.
//
// A tool module is what generate writes from its record, tool.yaml: the
// CLI's commands and flags, its install, its bindings. A method written by
// hand beside them could not be written again with the rest, and its callers
// would call a surface no record describes. So every Go file of a tool module
// outside its internal directory must carry Go's generated header, read with
// go/ast.IsGenerated, but its pinned.go, which holds its pins as constants and
// nothing else. What a caller needs beyond the generated surface lives
// with the caller, or in a library or module of its own.
//
// It fails too on a Go file generate/tools wrote where no record is, as when a
// tool.yaml was deleted or moved: nothing writes that module again, and no
// check that finds tool modules by their records sees it.
//
// Its receipt examines each Go file of both kinds, and finds each that was neither
// generated nor pins alone, and each whose module has no record.
// +check
func (*Validate) ToolModulesGenerated(ctx context.Context, ws *dagger.Workspace) error {
	return verdict(ctx, modules.Generated, toolModulesGeneratedFiles.Source(ws))
}
