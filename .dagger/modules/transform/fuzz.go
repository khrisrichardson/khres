// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"

	"dagger/transform/internal/dagger"
)

// fuzzChecks is how a fuzz target's doc comment begins after its name, so the
// rest says the property it checks.
const fuzzChecks = " checks that "

// fuzzTarget is a Go fuzz target: its name, file and line, and the property its
// doc comment says it checks.
type fuzzTarget struct {
	name, file string
	line       int
	property   string
}

// fuzzTable returns a Markdown table of the workspace's Go fuzz targets, each
// linked from a README in dir, with the property it checks, from its doc
// comment. A target whose doc comment does not say what it checks fails, so
// the table cannot list one without its property.
func (t *tables) fuzzTable(ctx context.Context, dir string) (string, error) {
	authored, err := attributesdirectory.WithoutGenerated(ctx, t.source)
	if err != nil {
		return "", err
	}

	hits, err := authored.Search(ctx, "func Fuzz", dagger.DirectorySearchOpts{
		Globs: []string{"**/*_test.go"}, Literal: true,
	})
	if err != nil {
		return "", fmt.Errorf("find fuzz targets: %w", err)
	}

	var files []string

	for i := range hits {
		file, err := hits[i].FilePath(ctx)
		if err != nil {
			return "", err
		}

		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}

	var targets []fuzzTarget

	for _, file := range files {
		contents, err := authored.File(file).Contents(ctx)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", file, err)
		}

		found, err := fuzzTargets(file, contents)
		if err != nil {
			return "", err
		}

		targets = append(targets, found...)
	}

	// Two packages may each have a target of the same name, so the file and
	// line order them too, and the table reads the same however the search
	// returns the files.
	slices.SortFunc(targets, func(a, b fuzzTarget) int {
		return cmp.Or(
			strings.Compare(a.name, b.name),
			strings.Compare(a.file, b.file),
			cmp.Compare(a.line, b.line),
		)
	})

	var b strings.Builder
	b.WriteString("| Target | Property |\n| :--- | :--- |\n")

	for _, f := range targets {
		link, err := mdtable.Link(dir, "`"+f.name+"`", f.file, f.line)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "| %s | %s |\n", link, mdtable.Cell(f.property))
	}

	return b.String(), nil
}

// fuzzTargets returns the fuzz targets a Go test file declares: its top-level
// functions named Fuzz followed by a capital letter, as go test runs them.
func fuzzTargets(file, contents string) ([]fuzzTarget, error) {
	fset := token.NewFileSet()

	f, err := parser.ParseFile(fset, file, contents, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	var out []fuzzTarget

	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)

		name := ""
		if ok {
			name = fn.Name.Name
		}

		if !ok || fn.Recv != nil || !isFuzzName(name) {
			continue
		}

		doc := strings.Join(strings.Fields(fn.Doc.Text()), " ")

		property, ok := strings.CutPrefix(doc, name+fuzzChecks)
		if !ok {
			return nil, fmt.Errorf("%s: the doc comment of %s does not begin %q",
				file, name, name+fuzzChecks)
		}

		out = append(out, fuzzTarget{
			name: name, file: file, line: fset.Position(fn.Pos()).Line,
			property: strings.ToUpper(property[:1]) + property[1:],
		})
	}

	return out, nil
}

// isFuzzName reports whether name is a fuzz target's, as go test reads it:
// Fuzz, then nothing or a character that is not a lower-case letter.
func isFuzzName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Fuzz")

	return ok && (rest == "" || rest[0] < 'a' || rest[0] > 'z')
}
