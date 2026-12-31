// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kind

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// filesType is the declaration library's type a check or generator declares
// what it reads and writes with, and reads the workspace through.
const filesType = "Files"

// filesName returns the name of the package-level declaration.Files a check or
// generator fn declares, as Go writes one: Pins declares pinsFiles, and SBOMScan
// sbomScanFiles.
func filesName(fn *ast.FuncDecl) string {
	name := []rune(fn.Name.Name)

	for i := range name {
		// The last capital of several starts the next word.
		if i > 0 && (!unicode.IsUpper(name[i]) ||
			i+1 < len(name) && unicode.IsLower(name[i+1])) {
			break
		}

		name[i] = unicode.ToLower(name[i])
	}

	return string(name) + filesType
}

// ownFiles returns the package-level declaration.Files fn declares, or nil when it
// declares none. Its name is that of fn in any case, since Dagger's name of a function,
// which the engine finds the Files by, says nothing of an initialism's.
func ownFiles(pass *analysis.Pass, fn *ast.FuncDecl) types.Object {
	scope := pass.Pkg.Scope()

	for _, name := range scope.Names() {
		if !strings.EqualFold(name, fn.Name.Name+filesType) {
			continue
		}

		if v, ok := scope.Lookup(name).(*types.Var); ok && isFiles(v.Type()) {
			return v
		}
	}

	return nil
}

// reportWorkspaceReads reports where a check or generator reads the workspace
// other than through the declaration.Files it declares, so what it declares it
// reads is all it can read. A check or generator declares its Files in a
// package-level variable named for it, when it takes the workspace, and calls
// only that variable's methods. It passes the workspace only to a method of
// that Files, such as Source, or WithDaggerModuleFile, which writes the
// module's own directory; to a call that also takes that Files, such as
// directory.Resolved, which reads the workspace through it; and to a function of
// the package, which takes a declaration.Files too and is held to the same rule,
// calling only that parameter's methods. Since Dagger calls New before any
// check or generator, a module that holds one takes no workspace in New. Any
// other function, such as one a person calls with the workspace, reads it as it
// likes.
func reportWorkspaceReads(pass *analysis.Pass, m *module) {
	declares := slices.Concat(m.checks, m.gens)
	if len(declares) == 0 {
		return
	}

	reportNewReads(pass, m)
	decls := funcDecls(pass)
	done := map[*ast.FuncDecl]bool{}

	queue := slices.Clone(declares)
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]

		if done[fn] || fn.Body == nil {
			continue
		}

		done[fn] = true

		var own types.Object

		if slices.Contains(declares, fn) && takesWorkspace(pass, m, fn) {
			if own = ownFiles(pass, fn); own == nil {
				pass.Reportf(fn.Name.Pos(), "%s declares no declaration.%s: a check or "+
					"generator declares what it reads and writes in a package-level %s",
					fn.Name.Name, filesType, filesName(fn))
			}
		}

		if slices.Contains(m.gens, fn) {
			reportUnheld(pass, fn, own)
		}

		for _, callee := range reportReadsIn(pass, m, fn, own) {
			if decl := decls[callee]; decl != nil {
				queue = append(queue, decl)
			}
		}
	}
}

// reportNewReads reports a workspace parameter of m's New.
func reportNewReads(pass *analysis.Pass, m *module) {
	if m.newFn == nil {
		return
	}

	for _, field := range m.newFn.Type.Params.List {
		if isDagger(pass.TypesInfo.TypeOf(field.Type), m.name, "Workspace") {
			pass.Reportf(field.Pos(), "New takes the workspace: a module with checks or "+
				"generators reads it only in each, through its declaration.%s", filesType)
		}
	}
}

// funcDecls returns the package's functions with bodies, by object.
func funcDecls(pass *analysis.Pass) map[types.Object]*ast.FuncDecl {
	decls := map[types.Object]*ast.FuncDecl{}

	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				decls[pass.TypesInfo.Defs[fn.Name]] = fn
			}
		}
	}

	return decls
}

// reportReadsIn reports each use of a workspace parameter of fn that is not one
// reportWorkspaceReads allows, and each declaration.Files it uses that is not
// its own: own, a check's or generator's, or else one of its parameters. It
// returns the functions of the package fn passes the workspace to.
func reportReadsIn(
	pass *analysis.Pass, m *module, fn *ast.FuncDecl, own types.Object,
) []types.Object {
	workspaces, files := params(pass, m, fn)
	if own != nil {
		files = map[types.Object]bool{own: true}
	}

	var callees []types.Object

	allowed := map[*ast.Ident]bool{}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		callee, _ := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
		if isFilesMethod(callee) {
			reportForeignFiles(pass, fn, call, files)
		}

		for _, arg := range call.Args {
			if isFiles(pass.TypesInfo.TypeOf(arg)) && !refersTo(pass, arg, files) {
				pass.Reportf(arg.Pos(), "%s passes a declaration.%s that is not its own",
					fn.Name.Name, filesType)
			}

			id, ok := ast.Unparen(arg).(*ast.Ident)
			if !ok || !workspaces[pass.TypesInfo.Uses[id]] {
				continue
			}

			allowed[id] = true

			switch {
			case isFilesMethod(callee):
			case callee != nil && callee.Pkg() == pass.Pkg:
				callees = append(callees, callee.Origin())
			case takesOwnFiles(pass, call, files):
			default:
				pass.Reportf(id.Pos(), "%s passes the workspace to %s: a check or generator "+
					"reads the workspace only through its declaration.%s",
					fn.Name.Name, calleeName(callee), filesType)
			}
		}

		return true
	})
	reportDirectReads(pass, fn, workspaces, allowed)

	return callees
}

// takesOwnFiles reports whether call takes one of files as an argument, so it
// reads the workspace it is passed through that Files.
func takesOwnFiles(pass *analysis.Pass, call *ast.CallExpr, files map[types.Object]bool) bool {
	return slices.ContainsFunc(call.Args, func(arg ast.Expr) bool {
		return refersTo(pass, arg, files)
	})
}

// params returns fn's workspace parameters and its declaration.Files ones.
func params(
	pass *analysis.Pass, m *module, fn *ast.FuncDecl,
) (workspaces, files map[types.Object]bool) {
	workspaces, files = map[types.Object]bool{}, map[types.Object]bool{}

	for _, field := range fn.Type.Params.List {
		t := pass.TypesInfo.TypeOf(field.Type)
		for _, name := range field.Names {
			obj := pass.TypesInfo.Defs[name]
			switch {
			case isDagger(t, m.name, "Workspace"):
				workspaces[obj] = true
			case isFiles(t):
				files[obj] = true
			}
		}
	}

	return workspaces, files
}

// reportDirectReads reports each use in fn of one of workspaces that is not
// among allowed.
func reportDirectReads(
	pass *analysis.Pass, fn *ast.FuncDecl,
	workspaces map[types.Object]bool, allowed map[*ast.Ident]bool,
) {
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if ok && workspaces[pass.TypesInfo.Uses[id]] && !allowed[id] {
			pass.Reportf(id.Pos(), "%s reads the workspace directly: a check or generator "+
				"reads it only through its declaration.%s", fn.Name.Name, filesType)
		}

		return true
	})
}

// reportForeignFiles reports call, a method of declaration.Files, unless its
// receiver is one of files.
func reportForeignFiles(
	pass *analysis.Pass, fn *ast.FuncDecl, call *ast.CallExpr, files map[types.Object]bool,
) {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if ok && refersTo(pass, sel.X, files) {
		return
	}

	pass.Reportf(call.Pos(), "%s reads through a declaration.%s that is not its own",
		fn.Name.Name, filesType)
}

// refersTo reports whether expr is an identifier of one of objs.
func refersTo(pass *analysis.Pass, expr ast.Expr, objs map[types.Object]bool) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)

	return ok && objs[pass.TypesInfo.Uses[id]]
}

// isFiles reports whether t is declaration.Files.
func isFiles(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)

	return ok && named.Obj().Name() == filesType && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == declarationPackage
}

// isFilesMethod reports whether fn is a method of declaration.Files.
func isFilesMethod(fn *types.Func) bool {
	if fn == nil {
		return false
	}

	recv := fn.Signature().Recv()

	return recv != nil && isFiles(recv.Type())
}

// takesWorkspace reports whether fn has a workspace parameter.
func takesWorkspace(pass *analysis.Pass, m *module, fn *ast.FuncDecl) bool {
	return slices.ContainsFunc(fn.Type.Params.List, func(f *ast.Field) bool {
		return isDagger(pass.TypesInfo.TypeOf(f.Type), m.name, "Workspace")
	})
}

// calleeName returns fn's name, qualified by its package's, or "a function
// value" when the callee is not a declared function.
func calleeName(fn *types.Func) string {
	if fn == nil {
		return "a function value"
	}

	if fn.Pkg() == nil {
		return fn.Name()
	}

	return fn.Pkg().Name() + "." + fn.Name()
}
