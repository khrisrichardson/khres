// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kind

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// holdPackage is the library whose Changes holds a generator to the
// declaration.Files it declares.
const holdPackage = "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"

// reportUnheld reports a generator fn that returns a change and an error, and
// declares own, its declaration.Files, unless its first statement defers
// hold.Changes with own and its two results. Changes then refuses a change
// outside what fn declares however it runs, under a reconcile or a plain
// dagger generate.
func reportUnheld(pass *analysis.Pass, fn *ast.FuncDecl, own types.Object) {
	results := fn.Type.Results
	if own == nil || fn.Body == nil || results == nil || results.NumFields() != 2 {
		return
	}

	if len(fn.Body.List) > 0 && defersHold(pass, fn.Body.List[0], own, results) {
		return
	}

	pass.Reportf(fn.Name.Pos(), "%s is a generator: its first statement defers hold.Changes "+
		"with %s and its named results, so it refuses a change outside what it declares "+
		"however it runs", fn.Name.Name, own.Name())
}

// defersHold reports whether stmt is defer hold.Changes(ctx, own, &a, &b),
// a and b the results.
func defersHold(pass *analysis.Pass, stmt ast.Stmt, own types.Object, results *ast.FieldList) bool {
	d, ok := stmt.(*ast.DeferStmt)
	if !ok || len(d.Call.Args) != 4 {
		return false
	}

	callee, ok := typeutil.Callee(pass.TypesInfo, d.Call).(*types.Func)
	if !ok || callee.Name() != "Changes" || callee.Pkg() == nil ||
		callee.Pkg().Path() != holdPackage {
		return false
	}

	if id, ok := ast.Unparen(d.Call.Args[1]).(*ast.Ident); !ok || pass.TypesInfo.Uses[id] != own {
		return false
	}

	return addressesResults(pass, d.Call.Args[2:], results)
}

// addressesResults reports whether args are &a, &b, a and b the two named
// results.
func addressesResults(pass *analysis.Pass, args []ast.Expr, results *ast.FieldList) bool {
	var names []*ast.Ident
	for _, field := range results.List {
		names = append(names, field.Names...)
	}

	if len(names) != 2 {
		return false
	}

	for i, arg := range args {
		u, ok := ast.Unparen(arg).(*ast.UnaryExpr)
		if !ok || u.Op != token.AND {
			return false
		}

		id, ok := u.X.(*ast.Ident)
		if !ok || pass.TypesInfo.Uses[id] != pass.TypesInfo.Defs[names[i]] {
			return false
		}
	}

	return true
}
