// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"slices"
	"strings"

	daggername "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
)

// functionLocation is where a module's function is declared: its file, from the
// repository root, and the line its func keyword is on.
type functionLocation struct {
	file string
	line int
	// receiver is the type the method is declared on.
	receiver string
}

// moduleDirs returns the source directory of each of the workspace's own
// modules, by name, as dagger.toml records them, read once. A module from
// outside the workspace, such as an SDK's, has none.
func (t *tables) moduleDirs(ctx context.Context) (map[string]string, error) {
	return t.dirs.get(func() (map[string]string, error) { return t.readModuleDirs(ctx) })
}

// readModuleDirs reads what moduleDirs returns.
func (t *tables) readModuleDirs(ctx context.Context) (map[string]string, error) {
	contents, err := t.source.File("dagger.toml").Contents(ctx)
	if err != nil {
		return nil, err
	}

	return daggertoml.Modules(contents)
}

// declarations returns where each method of the module in dir is declared, by
// its name folded to lower case, parsed once. Only the module's own top-level
// Go files count: not its tests, nor the code the SDK generates.
func (t *tables) declarations(
	ctx context.Context, dir string,
) (map[string][]functionLocation, error) {
	return t.decls.get(dir, func() (map[string][]functionLocation, error) {
		return t.readDeclarations(ctx, dir)
	})
}

// readDeclarations reads what declarations returns.
func (t *tables) readDeclarations(
	ctx context.Context, dir string,
) (map[string][]functionLocation, error) {
	files, err := t.source.Directory(dir).Glob(ctx, "*.go")
	if err != nil {
		return nil, err
	}

	decls := map[string][]functionLocation{}
	fset := token.NewFileSet()

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, ".gen.go") {
			continue
		}

		file := path.Join(dir, f)

		contents, err := t.source.File(file).Contents(ctx)
		if err != nil {
			return nil, err
		}

		parsed, err := parser.ParseFile(fset, file, contents, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		for _, d := range parsed.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil {
				key := strings.ToLower(fn.Name.Name)
				decls[key] = append(decls[key], functionLocation{
					file:     file,
					line:     fset.Position(fn.Pos()).Line,
					receiver: receiverName(fn.Recv.List[0].Type),
				})
			}
		}
	}

	return decls, nil
}

// declared returns where the function Dagger names name, such as
// dagger-validate/project-readmes, is declared, and false for one of a module
// outside the workspace, or one it cannot find.
func (t *tables) declared(ctx context.Context, name string) (functionLocation, bool, error) {
	module, rest, ok := strings.Cut(name, "/")
	if !ok {
		return functionLocation{}, false, nil
	}

	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return functionLocation{}, false, err
	}

	dir, ok := dirs[module]
	if !ok {
		return functionLocation{}, false, nil
	}

	decls, err := t.declarations(ctx, dir)
	if err != nil {
		return functionLocation{}, false, err
	}

	function := rest[strings.LastIndex(rest, "/")+1:]
	candidates := decls[strings.ReplaceAll(function, "-", "")]

	if !strings.Contains(rest, "/") {
		// A function of the module itself is a method of its main object.
		main := daggername.MainObject(module)

		i := slices.IndexFunc(candidates, func(d functionLocation) bool { return d.receiver == main })
		if i < 0 {
			return functionLocation{}, false, nil
		}

		return candidates[i], true, nil
	}
	// A function of a nested object is linked only when one type declares a
	// method of its name: which type the path leads to is Dagger's to say.
	if len(candidates) != 1 {
		return functionLocation{}, false, nil
	}

	return candidates[0], true, nil
}

// receiverName returns the name of a method's receiver type, T for *T.
func receiverName(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}

	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}

	return ""
}

// linked returns text, a Markdown code span, linked from a README in dir to
// where the function name is declared, or as it is when that is not found.
func (t *tables) linked(ctx context.Context, dir, text, name string) (string, error) {
	d, ok, err := t.declared(ctx, name)
	if err != nil || !ok {
		return text, err
	}

	return linkTo(dir, text, d.file, d.line)
}

// moduleLink returns text linked from a README in dir to the directory of the
// module name, or as it is when the module is not the workspace's own.
func (t *tables) moduleLink(ctx context.Context, dir, text, name string) (string, error) {
	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return "", err
	}

	module, ok := dirs[name]
	if !ok {
		return text, nil
	}

	return linkTo(dir, text, module, 0)
}

// linkTo returns text linked from a README in dir to file, at line when it is
// not zero, with the path relative to dir.
func linkTo(dir, text, file string, line int) (string, error) {
	rel, err := filepath.Rel(dir, file)
	if err != nil {
		return "", err
	}

	target := filepath.ToSlash(rel)
	if line > 0 {
		target += fmt.Sprintf("#L%d", line)
	}

	return "[" + text + "](" + target + ")", nil
}
