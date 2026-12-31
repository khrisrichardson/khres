// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// workspaceType is the name of Dagger's type of a workspace.
const workspaceType = "Workspace"

// function is a function or method, in file.
type function struct {
	file *ast.File
	decl *ast.FuncDecl
}

// typeSpec is what a type is declared as, in file.
type typeSpec struct {
	file *ast.File
	expr ast.Expr
}

// takesNothing reports whether p shows that the check Dagger names fn is given nothing
// of the workspace: p exports each function on the way to it, none of them, nor the
// module's New, has an argument that Dagger fills from the workspace. What a setting of
// dagger.toml gives New is not among these: it is the workspace's to say, not the
// module's.
func (p *pkg) takesNothing(fn string) bool {
	if p.takes("New") {
		return false
	}

	for part := range strings.SplitSeq(fn, "/") {
		found := false

		for name := range p.funcs {
			if ast.IsExported(name) && named(name, part) {
				if p.takes(name) {
					return false
				}

				found = true
			}
		}

		if !found {
			return false
		}
	}

	return true
}

// takes reports whether Dagger gives a function or method of p by that name something of
// the workspace: an argument that a path of the workspace is the default of, or one of a
// type that may be a workspace.
func (p *pkg) takes(name string) bool {
	return slices.ContainsFunc(p.funcs[name], func(fn function) bool {
		params := fn.decl.Type.Params

		// The parser leaves an argument's comment to the file.
		defaulted := slices.ContainsFunc(fn.file.Comments, func(c *ast.CommentGroup) bool {
			return params.Pos() < c.Pos() && c.End() <= params.End() &&
				strings.Contains(c.Text(), "+defaultPath")
		})

		return defaulted || slices.ContainsFunc(params.List, func(field *ast.Field) bool {
			return p.mayBeWorkspace(fn.file, field.Type)
		})
	})
}

// mayBeWorkspace reports whether x, a type in file, may be a workspace. Only a basic type,
// a context, one of Dagger's types but the workspace's, or a type that p declares as one of
// these, shows that it is none.
func (p *pkg) mayBeWorkspace(file *ast.File, x ast.Expr) bool {
	// A type declared in terms of itself is none of these, so each is followed once.
	for range len(p.types) + 1 {
		x = element(x)

		id, ok := x.(*ast.Ident)
		if !ok {
			break
		}

		declared, ok := p.types[id.Name]
		if !ok {
			return types.Universe.Lookup(id.Name) == nil
		}

		file, x = declared.file, declared.expr
	}

	selected, ok := x.(*ast.SelectorExpr)
	if !ok {
		return true
	}

	from, ok := selected.X.(*ast.Ident)
	if !ok {
		return true
	}

	importPath, _ := imported(file, from.Name)

	return importPath != "context" &&
		(path.Base(importPath) != "dagger" || selected.Sel.Name == workspaceType)
}

// element returns the type that x, a type, is a pointer to, a list of, or either of
// those of, or x when it is neither.
func element(x ast.Expr) ast.Expr {
	for {
		switch t := x.(type) {
		case *ast.StarExpr:
			x = t.X
		case *ast.ArrayType:
			x = t.Elt
		case *ast.Ellipsis:
			x = t.Elt
		default:
			return x
		}
	}
}

// asking returns the Go files of source that name the function which asks Dagger for the
// workspace, and so may be given one that no argument names: none that is a test or that
// Dagger generates, which only defines it. A module is held to those in its directory: one
// that a package of another Go module holds is not followed.
func asking(ctx context.Context, source tree.Tree) ([]string, error) {
	found, err := source.Search(ctx, `\bCurrent`+workspaceType+`\b`, []string{"**/*.go"})
	if err != nil {
		return nil, fmt.Errorf("find what asks for the workspace: %w", err)
	}

	var files []string

	for _, match := range found {
		if !strings.HasSuffix(match.File, "_test.go") &&
			!strings.Contains("/"+match.File, "/internal/dagger/") {
			files = append(files, match.File)
		}
	}

	return files, nil
}

// holdsAny reports whether any of files is in dir or below it.
func holdsAny(dir string, files []string) bool {
	return slices.ContainsFunc(files, func(file string) bool {
		return dir == "." || strings.HasPrefix(file, dir+"/")
	})
}
