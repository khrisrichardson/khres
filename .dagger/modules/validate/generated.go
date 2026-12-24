// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/validate/internal/dagger"
)

// internalDirectory holds a Dagger module's SDK code and its clients'
// bindings, which the Go SDK writes and owns, apart from the module's own.
const internalDirectory = "internal"

// ruleNotGenerated is the rule of each of ToolModulesGenerated' findings.
const ruleNotGenerated = "tool-module-not-generated"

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
// Its receipt examines each of those files, and finds each that was not
// generated.
// +check
func (*Validate) ToolModulesGenerated(ctx context.Context, ws *dagger.Workspace) error {
	src := toolModulesGeneratedFiles.Source(ws)

	return keep(ctx, "validate tool-modules-generated", func(run *sarif.Run) error {
		return toolModulesGenerated(ctx, src, run)
	})
}

// toolModulesGenerated fills run with the Go files of each tool module of src,
// and each that was not generated, and returns why it could not run, if it
// could not.
func toolModulesGenerated(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	records, err := src.Glob(ctx, "**/"+record.File)
	if err != nil {
		return fmt.Errorf("find %s files: %w", record.File, err)
	}

	sources, err := src.Glob(ctx, "**/*.go")
	if err != nil {
		return fmt.Errorf("find Go files: %w", err)
	}

	files := toolModuleSources(records, sources)

	var (
		read  []string
		found []finding
	)

	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		isGenerated, err := generated(file, contents)
		if err != nil {
			return err
		}

		read = append(read, file)

		if !isGenerated {
			found = append(found, finding{file, ruleNotGenerated, "written by hand in a tool " +
				"module: move what it does to its caller, or to a library or module of its own"})
		}
	}

	outcome.Reported(run, outcome.KindFile, read...)
	judge(run, found)

	return nil
}

// toolModuleSources returns the Go files among sources that belong to the tool
// module of one of records, outside its internal directory, sorted.
func toolModuleSources(records, sources []string) []string {
	var found []string

	for _, file := range sources {
		for _, r := range records {
			dir := path.Dir(r)

			rel, ok := strings.CutPrefix(file, dir+"/")
			if dir == "." {
				rel, ok = file, true
			}

			if ok && !strings.HasPrefix(rel, internalDirectory+"/") {
				found = append(found, file)

				break
			}
		}
	}

	slices.Sort(found)

	return found
}

// generated reports whether contents, the Go file at file, carries Go's
// generated header, as go/ast reads it.
func generated(file, contents string) (bool, error) {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, contents,
		parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", file, err)
	}

	return ast.IsGenerated(parsed), nil
}
