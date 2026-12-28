// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package control is a golangci-lint module plugin that holds each check of a Dagger
// module to a control: an input planted for it, on which it must end as the control says.
//
// A check that finds nothing may be unable to find anything, so a check of what a caller
// has is run on planted inputs too, by a check of the same module. Such a check takes
// something to judge: the workspace, or an item of a collection, which is its receiver.
// Its control is a Control of the outcome package whose Check is its DAG link. A check
// that takes nothing plants its own inputs, so it needs none.
//
// Whether a check has a control of each outcome is Judge's to say, when it runs them. This
// says which have none at all, which nothing that runs could.
package control

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"github.com/iancoleman/strcase"
	"golang.org/x/tools/go/analysis"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/internal/directive"
	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/internal/module"
)

//nolint:gochecknoinits // a golangci-lint module plugin registers itself in init
func init() {
	register.Plugin("daggercontrol", New)
}

// Analyzer reports each check of a Dagger module that has no control, and each control
// of a check the module does not have.
var Analyzer = &analysis.Analyzer{
	Name: "daggercontrol",
	Doc:  "checks that a Dagger check of what a caller gives it has a control",
	Run:  run,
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

// GetLoadMode returns the load mode the analyzer needs: types, to tell a Control and the
// value of the constant that names its check.
func (plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

const (
	// controlPackage is the library whose Control plants an input for a check.
	controlPackage = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	// checkField is the field of a Control that names its check, and linkPrefix what
	// begins the DAG link it holds.
	checkField = "Check"
	linkPrefix = "dag://#"
)

func run(pass *analysis.Pass) (any, error) {
	name, ok := module.Name(pass.Pkg)
	if !ok {
		return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
	}

	main := strcase.ToCamel(name)
	controls := controlled(pass)
	// Dagger spells a name its own way, such as exportedApi for ExportedAPI, so names
	// are compared without their case.
	checks := map[string]bool{}

	for _, fn := range declared(pass) {
		receiver, given := takes(pass, fn, main)
		if receiver != main {
			receiver = main + receiver
		}

		link := linkPrefix + receiver + "." + strcase.ToLowerCamel(fn.Name.Name)
		checks[strings.ToLower(link)] = true

		if _, ok := controls[strings.ToLower(link)]; given && !ok {
			pass.Reportf(fn.Name.Pos(), "check %s has no control: plant an input it must report, "+
				"one it must pass and one it cannot judge, each a control.Control whose Check is %q",
				fn.Name.Name, link)
		}
	}

	for link, at := range controls {
		if !checks[link] {
			pass.Reportf(at, "a control names a check that this module does not have")
		}
	}

	return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
}

// declared returns the checks the package declares.
func declared(pass *analysis.Pass) []*ast.FuncDecl {
	var out []*ast.FuncDecl

	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv != nil && directive.Has(fn.Doc, directive.Check) {
				out = append(out, fn)
			}
		}
	}

	return out
}

// takes returns the name of the type fn, a check, is a method of, and whether it is given
// something to judge: an argument besides its context, or a receiver other than main, the
// module's main object, which is an item of a collection.
func takes(pass *analysis.Pass, fn *ast.FuncDecl, main string) (receiver string, given bool) {
	sig, ok := pass.TypesInfo.Defs[fn.Name].Type().(*types.Signature)
	if !ok {
		return "", false
	}

	of := sig.Recv().Type()
	if p, ok := of.(*types.Pointer); ok {
		of = p.Elem()
	}

	if named, ok := of.(*types.Named); ok {
		receiver = named.Obj().Name()
	}

	for p := range sig.Params().Variables() {
		if p.Type().String() != "context.Context" {
			given = true
		}
	}

	return receiver, given || receiver != main
}

// controlled returns where each check a Control of the package names is named, by its
// link in lower case.
func controlled(pass *analysis.Pass) map[string]token.Pos {
	out := map[string]token.Pos{}

	add := func(field *ast.Ident, value ast.Expr) {
		of, ok := pass.TypesInfo.Uses[field].(*types.Var)
		if !ok || !of.IsField() || of.Name() != checkField ||
			of.Pkg() == nil || of.Pkg().Path() != controlPackage {
			return
		}

		if v := pass.TypesInfo.Types[value].Value; v != nil && v.Kind() == constant.String {
			out[strings.ToLower(constant.StringVal(v))] = value.Pos()
		}
	}

	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok {
					add(key, n.Value)
				}
			case *ast.AssignStmt:
				for i, left := range n.Lhs {
					if sel, ok := left.(*ast.SelectorExpr); ok && len(n.Lhs) == len(n.Rhs) {
						add(sel.Sel, n.Rhs[i])
					}
				}
			}

			return true
		})
	}

	return out
}
