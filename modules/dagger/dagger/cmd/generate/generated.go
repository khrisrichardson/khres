// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
)

// generated fails unless src, the Go a template named name renders, is
// generated code by Go's convention: a line "// Code generated ... DO NOT
// EDIT." before its package clause, as go/ast reads it. Every Go file a
// generator of this module writes, it owns whole, so each analyzer that
// honors the line leaves the file to the generator's stale check.
func generated(name string, src []byte) error {
	file, err := parser.ParseFile(token.NewFileSet(), name, src,
		parser.ParseComments|parser.PackageClauseOnly)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}

	if !ast.IsGenerated(file) {
		return fmt.Errorf("%s renders Go without a %q line before its package clause",
			name, "// Code generated ... DO NOT EDIT.")
	}

	return nil
}
