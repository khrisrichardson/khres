// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package generated renders the Go files this module's generators write.
package generated

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"text/template"
)

// Go returns the Go source that t's template name renders with data, as gofmt
// formats it. It fails unless that is generated code by Go's convention: a line
// "// Code generated ... DO NOT EDIT." before its package clause, as go/ast
// reads it. Every Go file a generator of this module writes, it owns whole, so
// each analyzer that honors the line leaves the file to the generator's stale
// check.
func Go(t *template.Template, name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}

	src, err := format.Source(buf.Bytes())
	if err != nil {
		return "", fmt.Errorf("gofmt %s: %w", name, err)
	}

	file, err := parser.ParseFile(token.NewFileSet(), name, src,
		parser.ParseComments|parser.PackageClauseOnly)
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", name, err)
	}

	if !ast.IsGenerated(file) {
		return "", fmt.Errorf("%s renders Go without a %q line before its package clause",
			name, "// Code generated ... DO NOT EDIT.")
	}

	return string(src), nil
}
