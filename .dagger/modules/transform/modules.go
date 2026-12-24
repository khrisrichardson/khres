// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	daggername "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

// describedAs opens the summary of every module's package doc, so the rest
// of it reads as what the module is.
const describedAs = "Package main is "

// modulesTable returns a Markdown table of the modules of the project in dir,
// each with its directory and what it is: the summary of its package doc, which
// Dagger shows as the module's description, without "Package main is ".
func (t *tables) modulesTable(ctx context.Context, dir string) (string, error) {
	byProject, err := t.projectModules(ctx)
	if err != nil {
		return "", err
	}

	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return "", err
	}

	modules := byProject[dir]
	if len(modules) == 0 {
		return "", errors.New("a modules table outside a project with modules: " +
			"remove its BEGIN and END modules markers")
	}

	var b strings.Builder
	b.WriteString("| Module | Path | What it is |\n| :--- | :--- | :--- |\n")

	for _, m := range modules {
		source, ok := dirs[m]
		if !ok {
			return "", fmt.Errorf("module %s is not in dagger.toml", m)
		}

		what, err := t.moduleSummary(ctx, source)
		if err != nil {
			return "", fmt.Errorf("module %s: %w", m, err)
		}

		shown := declaration.DaggerModuleHome(source)
		rel := strings.TrimPrefix(strings.TrimPrefix(shown, dir), "/")

		link, err := mdtable.Link(dir, "`"+rel+"`", shown, 0)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", m, link, mdtable.Cell(what))
	}

	return b.String(), nil
}

// moduleSummary returns what the module in source is, as describedBy reads it
// from its main.go, the file that declares its main object.
func (t *tables) moduleSummary(ctx context.Context, source string) (string, error) {
	file := path.Join(source, "main.go")

	contents, err := t.source.File(file).Contents(ctx)
	if err != nil {
		return "", err
	}

	return describedBy(file, contents)
}

// describedBy returns what the Go file named file, with contents, says its
// module is: the summary of its package doc, without "Package main is " and its
// final period, capitalized.
func describedBy(file, contents string) (string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, contents,
		parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return "", err
	}

	if f.Doc == nil {
		return "", fmt.Errorf("%s has no package doc", file)
	}

	summary := firstSentence(strings.Join(strings.Fields(f.Doc.Text()), " "))

	what, ok := strings.CutPrefix(summary, describedAs)
	if !ok {
		return "", fmt.Errorf("the package doc of %s must open with %q, not %q",
			file, describedAs, summary)
	}

	what = strings.TrimSuffix(what, ".")
	r, size := utf8.DecodeRuneInString(what)

	return string(unicode.ToUpper(r)) + what[size:], nil
}

// serviceMethod is the method of a module's main object that returns the
// server it runs, which daggerkind holds every service module to.
const serviceMethod = "Service"

// serviceLine returns the line of main.go, in the module in source, that
// declares its main object's Service method, and false when it declares none:
// the module is not a service.
func (t *tables) serviceLine(
	ctx context.Context, name, source string,
) (line int, ok bool, err error) {
	file := path.Join(source, "main.go")

	contents, err := t.source.File(file).Contents(ctx)
	if err != nil {
		return 0, false, err
	}

	return serviceDecl(file, contents, daggername.MainObject(name))
}

// serviceDecl returns the line at which the Go file named file, with contents,
// declares the Service method of the type named object.
func serviceDecl(file, contents, object string) (line int, ok bool, err error) {
	fset := token.NewFileSet()

	f, err := parser.ParseFile(fset, file, contents, parser.SkipObjectResolution)
	if err != nil {
		return 0, false, err
	}

	for _, d := range f.Decls {
		fn, isFunc := d.(*ast.FuncDecl)
		if !isFunc || fn.Recv == nil || len(fn.Recv.List) != 1 || fn.Name.Name != serviceMethod {
			continue
		}

		recv := fn.Recv.List[0].Type
		if star, isPtr := recv.(*ast.StarExpr); isPtr {
			recv = star.X
		}

		if id, isIdent := recv.(*ast.Ident); isIdent && id.Name == object {
			return fset.Position(fn.Pos()).Line, true, nil
		}
	}

	return 0, false, nil
}
