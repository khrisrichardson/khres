// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package registration finds the Go packages of a tree that register with a
// registry: those whose init function calls one of the registry's functions,
// as a database/sql driver registers itself. A program has what a package
// registers only when it imports the package, so a program that reads a
// registry imports each registrant, and Registrants finds them, so that list
// is found rather than written by hand. Readers finds the packages that read
// a registry, by the functions they read it through, and Importers the
// packages that import one, directly or not, so the programs that need every
// registrant are found too.
//
// It reads Go's source, with go/parser, and Go's modules, with modfile: it
// rests on tree for the files, and on nothing else of the workspace.
package registration

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// goSources are the Go files a registrant's init may lie in: a test's
// registrations are the test's own.
var goSources = []string{"**/*.go"}

// testSuffix ends the name of a test's Go file.
const testSuffix = "_test.go"

// A Function is a function of a registry, one a registrant calls to register
// or a reader calls to read what is registered, by the import path of its
// package and its name, such as github.com/example/registry and Register.
type Function struct {
	Package string
	Name    string
}

// A Package is a Go package of the tree, one that registers with a registry
// or reads it.
type Package struct {
	// ImportPath is its import path.
	ImportPath string
	// Dir is its directory in the tree.
	Dir string
}

// Registrants returns the Go packages of source whose init function calls
// one of functions, sorted by import path. A call counts when its package
// imports the function's package, by any name, and calls it as
// name.Function; a test's files are left out, and so is the registry's own
// package, which a program that reads the registry imports already. A
// package's import path is its module's path, from the nearest go.mod above
// it, joined with its directory below that go.mod.
func Registrants(ctx context.Context, source tree.Tree, functions ...Function) ([]Package, error) {
	return callers(ctx, source, true, functions)
}

// Readers returns the Go packages of source that call one of functions
// anywhere, sorted by import path, as Registrants finds those that call one
// in an init: the packages that read a registry, by the functions it reads
// through.
func Readers(ctx context.Context, source tree.Tree, functions ...Function) ([]Package, error) {
	return callers(ctx, source, false, functions)
}

// callers returns the Go packages of source that call one of functions, in an
// init function when inInit is true.
func callers(
	ctx context.Context, source tree.Tree, inInit bool, functions []Function,
) ([]Package, error) {
	if len(functions) == 0 {
		return nil, errors.New("find callers: no function to find calls of")
	}

	names := make([]string, 0, len(functions))
	for _, f := range functions {
		names = append(names, regexp.QuoteMeta(f.Name))
	}

	names = slices.Compact(slices.Sorted(slices.Values(names)))

	matches, err := source.Search(ctx, `\b(`+strings.Join(names, "|")+`)\(`, goSources)
	if err != nil {
		return nil, fmt.Errorf("find calls of %s: %w", strings.Join(names, ", "), err)
	}

	dirs := map[string]bool{}

	for _, m := range matches {
		if strings.HasSuffix(m.File, testSuffix) || dirs[path.Dir(m.File)] {
			continue
		}

		contents, err := source.Contents(ctx, m.File)
		if err != nil {
			return nil, err
		}

		calls, err := callsIn(m.File, contents, inInit, functions)
		if err != nil {
			return nil, err
		}

		if calls {
			dirs[path.Dir(m.File)] = true
		}
	}

	out := make([]Package, 0, len(dirs))
	for dir := range dirs {
		importPath, err := importPathOf(ctx, source, dir)
		if err != nil {
			return nil, err
		}

		out = append(out, Package{ImportPath: importPath, Dir: dir})
	}

	slices.SortFunc(out, func(a, b Package) int { return cmp.Compare(a.ImportPath, b.ImportPath) })

	return out, nil
}

// callsIn reports whether the Go file named file, whose source is contents,
// calls one of functions: in an init function when inInit is true, else in
// any function.
func callsIn(file, contents string, inInit bool, functions []Function) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, contents, parser.SkipObjectResolution)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", file, err)
	}

	imported := map[string]string{}

	for _, spec := range f.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return false, fmt.Errorf("parse %s: import %s: %w", file, spec.Path.Value, err)
		}

		imported[localName(spec, importPath)] = importPath
	}

	found := false

	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || inInit && (fn.Recv != nil || fn.Name.Name != "init") {
			continue
		}

		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return !found
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return !found
			}

			x, ok := sel.X.(*ast.Ident)
			if !ok {
				return !found
			}

			found = slices.Contains(functions, Function{Package: imported[x.Name], Name: sel.Sel.Name})

			return !found
		})

		if found {
			return true, nil
		}
	}

	return false, nil
}

// majorVersion is the last element of an import path that names a module's
// major version, such as v2, which is not the package's name.
var majorVersion = regexp.MustCompile(`^v\d+$`)

// localName returns the name a file refers to the package it imports by spec
// as: the name the import gives, or else the last element of its path that is
// not a major version, which is the package's name by Go's convention.
func localName(spec *ast.ImportSpec, importPath string) string {
	if spec.Name != nil {
		return spec.Name.Name
	}

	elems := strings.Split(importPath, "/")
	if len(elems) > 1 && majorVersion.MatchString(elems[len(elems)-1]) {
		return elems[len(elems)-2]
	}

	return elems[len(elems)-1]
}

// importPathOf returns the import path of the package in dir: its module's
// path, from the nearest go.mod at or above dir, joined with dir below it.
func importPathOf(ctx context.Context, source tree.Tree, dir string) (string, error) {
	for d := dir; ; d = path.Dir(d) {
		mod := path.Join(d, "go.mod")

		ok, err := source.Exists(ctx, mod)
		if err != nil {
			return "", err
		}

		if ok {
			contents, err := source.Contents(ctx, mod)
			if err != nil {
				return "", err
			}

			modulePath := modfile.ModulePath([]byte(contents))
			if modulePath == "" {
				return "", fmt.Errorf("%s names no module", mod)
			}

			rel := strings.TrimPrefix(strings.TrimPrefix(dir, d), "/")
			if d == "." {
				rel = dir
			}

			if rel == "." || rel == "" {
				return modulePath, nil
			}

			return modulePath + "/" + rel, nil
		}

		if d == "." || d == "/" {
			return "", fmt.Errorf("no go.mod at or above %s", dir)
		}
	}
}
