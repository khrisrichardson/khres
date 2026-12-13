// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package daggerdoc is a golangci-lint module plugin that holds the doc comments
// of Dagger checks and generators to this workspace's convention.
//
// Dagger shows only the first line of a function's doc comment, in dagger
// check -l, dagger generate -l and the generated README tables. So that line
// must be a whole sentence on its own: it starts with the function's name and
// ends with a period, and a blank comment line or a directive follows it. A
// check's summary says what makes it fail: "Lint fails when ...".
//
// Dagger also shows the first comment of the file that declares a module's main
// object as the module's description, and the docs tables read it there, so the
// main object is declared in main.go. That file opens with its package doc,
// and the license header every other file opens with follows the package
// clause; goheader leaves that one file to this analyzer.
package daggerdoc

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"github.com/iancoleman/strcase"
	"golang.org/x/tools/go/analysis"

	"github.com/khrisrichardson/khres/toolchains/golangci/golangci-lint/cmd/golangci-lint/linters/internal/directive"
)

//nolint:gochecknoinits // a golangci-lint module plugin registers itself in init
func init() {
	register.Plugin("daggerdoc", New)
}

// Analyzer reports Dagger checks and generators whose doc comment does not
// open with a one-line summary sentence.
var Analyzer = &analysis.Analyzer{
	Name: "daggerdoc",
	Doc: "checks that a Dagger check or generator opens its doc comment with a one-line " +
		"summary, and that a module's description is its package doc",
	Run: run,
}

// plugin is the golangci-lint module plugin.
type plugin struct{}

// New returns the plugin; it takes no settings.
func New(any) (register.LinterPlugin, error) {
	return plugin{}, nil
}

// BuildAnalyzers returns the plugin's analyzer.
func (plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{Analyzer}, nil
}

// GetLoadMode returns the load mode the analyzer needs: syntax only.
func (plugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

func run(pass *analysis.Pass) (any, error) {
	checkDescription(pass)

	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Doc == nil {
				continue
			}

			check := directive.Has(fn.Doc, directive.Check)
			if !check && !directive.Has(fn.Doc, directive.Generate) {
				continue
			}

			kind := "generator"
			if check {
				kind = "check"
			}

			if msg := problem(fn.Name.Name, directive.Lines(fn.Doc), check); msg != "" {
				pass.Reportf(fn.Name.Pos(), "%s %s: %s", kind, fn.Name.Name, msg)
			}
		}
	}

	return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
}

// problem returns what is wrong with the doc comment lines of a check or
// generator named name, or "".
func problem(name string, lines []string, check bool) string {
	first := lines[0]
	switch {
	case !strings.HasPrefix(first, name+" "):
		return "the summary must start with the function's name"
	case !strings.HasSuffix(first, "."):
		return "the summary must be one line ending with a period, since Dagger shows only the first line"
	case len(lines) > 1 && lines[1] != "" && !strings.HasPrefix(lines[1], "+"):
		return "the summary must stand alone: follow it with a blank comment line"
	case check && !strings.HasPrefix(first, name+" fails when "):
		return "a check's summary says what makes it fail: " + name + " fails when ..."
	}

	return ""
}

// moduleClient matches the import of a Dagger module's own client package,
// dagger/<name>/internal/dagger, which names the module.
var moduleClient = regexp.MustCompile(`^dagger/([^/]+)/internal/dagger$`)

// mainFile is the file that declares a module's main object.
const mainFile = "main.go"

// checkDescription reports a file that declares a Dagger module's main object
// whose first comment is not its package doc, which Dagger would show as the
// module's description, or whose package clause is not followed by the license
// header the package's other files open with.
func checkDescription(pass *analysis.Pass) {
	name := moduleName(pass.Files)
	if name == "" {
		return
	}

	object := strcase.ToCamel(name)

	main := mainObjectFile(pass.Files, object)
	if main == nil {
		return
	}

	if filepath.Base(pass.Fset.File(main.Package).Name()) != mainFile {
		pass.Reportf(main.Package, "module %s: declare the main object %s in %s, where "+
			"the docs tables read the module's description", name, object, mainFile)

		return
	}

	if main.Doc == nil || len(main.Comments) == 0 || main.Comments[0] != main.Doc {
		pass.Reportf(main.Package, "module %s: the package doc must be the first comment of the "+
			"file that declares the main object, since Dagger shows that comment as the "+
			"module's description", name)

		return
	}

	header := licenseHeader(pass.Files, main)
	if header == "" {
		return
	}

	if after := commentAfter(main, main.Package); after == nil || after.Text() != header {
		pass.Reportf(main.Package, "module %s: the license header the package's other files "+
			"open with must follow the package clause", name)
	}
}

// moduleName returns the name of the Dagger module files belong to, read from
// the import of its client package, or "".
func moduleName(files []*ast.File) string {
	for _, f := range files {
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}

			if m := moduleClient.FindStringSubmatch(path); m != nil {
				return m[1]
			}
		}
	}

	return ""
}

// mainObjectFile returns the file that declares the type named object, or nil.
func mainObjectFile(files []*ast.File, object string) *ast.File {
	for _, f := range files {
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}

			for _, spec := range gen.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == object {
					return f
				}
			}
		}
	}

	return nil
}

// licenseHeader returns the text of the first comment of another hand-written
// file of the package than main, which goheader holds to the license header,
// or "" when there is none.
func licenseHeader(files []*ast.File, main *ast.File) string {
	for _, f := range files {
		if f == main || ast.IsGenerated(f) || len(f.Comments) == 0 || f.Comments[0].Pos() > f.Package {
			continue
		}

		return f.Comments[0].Text()
	}

	return ""
}

// commentAfter returns the first comment of f after pos, or nil.
func commentAfter(f *ast.File, pos token.Pos) *ast.CommentGroup {
	for _, c := range f.Comments {
		if c.Pos() > pos {
			return c
		}
	}

	return nil
}
