// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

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
	"slices"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A Reference is a package-level variable a registrant names in its
// registration, by its package's import path and its name.
type Reference struct {
	Package string
	Name    string
}

// A Registration is a registrant's call of a registry's function, with the
// variables it passes as fields of the value it registers.
type Registration struct {
	// Registrant is the package that calls the function in its init.
	Registrant Package
	// Fields are the variables it passes, by the field they set.
	Fields map[string]Reference
}

// Registrations returns each call of fn in the init of a package of source,
// with the variable it passes for each of fields, sorted by the registrant's
// import path. The function's argument is a struct literal, or its address,
// that sets each of fields to a package-level variable: its own, by name, or
// another package's, as name.Variable. A field set to anything else, or not
// set, is refused, naming the file, since a variable is what a declaration
// read from source can name in turn; the field's value is then stated once,
// where the registrant states it. A test's files are left out.
func Registrations(
	ctx context.Context, source tree.Tree, fn Function, fields ...string,
) ([]Registration, error) {
	return RegistrationsWith(ctx, source, fn, fields, nil)
}

// RegistrationsWith returns what Registrations does for fields, with the variable each call
// passes for those of optional that it sets. One that it does not set is not among its
// Fields, and one set to anything but a package-level variable is refused all the same.
func RegistrationsWith(
	ctx context.Context, source tree.Tree, fn Function, fields, optional []string,
) ([]Registration, error) {
	if len(fields) == 0 {
		return nil, errors.New("find registrations: no field to read")
	}

	registrants, err := Registrants(ctx, source, fn)
	if err != nil {
		return nil, err
	}

	out := make([]Registration, 0, len(registrants))

	for _, r := range registrants {
		files, err := source.Glob(ctx, path.Join(tree.Exactly(r.Dir), "*.go"))
		if err != nil {
			return nil, fmt.Errorf("list the Go files of %s: %w", r.Dir, err)
		}

		found := false

		for _, file := range files {
			if strings.HasSuffix(file, testSuffix) {
				continue
			}

			contents, err := source.Contents(ctx, file)
			if err != nil {
				return nil, err
			}

			set, ok, err := initArguments(file, contents, r.ImportPath, fn, fields, optional)
			if err != nil {
				return nil, err
			}

			if ok {
				out, found = append(out, Registration{Registrant: r, Fields: set}), true

				break
			}
		}

		if !found {
			return nil, fmt.Errorf(
				"%s calls %s.%s but in no file Registrations reads", r.Dir, fn.Package, fn.Name)
		}
	}

	slices.SortFunc(out, func(a, b Registration) int {
		return cmp.Compare(a.Registrant.ImportPath, b.Registrant.ImportPath)
	})

	return out, nil
}

// initArguments returns the variables the Go file named file, of the package
// importPath, passes for fields, and for those of optional it sets, in the first
// call of fn in its init, and whether it calls fn there.
func initArguments(
	file, contents, importPath string, fn Function, fields, optional []string,
) (set map[string]Reference, found bool, err error) {
	fset := token.NewFileSet()

	f, err := parser.ParseFile(fset, file, contents, parser.SkipObjectResolution)
	if err != nil {
		return nil, false, fmt.Errorf("parse %s: %w", file, err)
	}

	imported, err := imports(file, f)
	if err != nil {
		return nil, false, err
	}

	call := initCall(f, imported, fn)
	if call == nil {
		return nil, false, nil
	}

	set, err = arguments(fset, call, importPath, imported, fn, fields, optional)

	return set, err == nil, err
}

// initCall returns the first call of fn in the init functions of the Go file
// f, or nil when they call none.
func initCall(f *ast.File, imported map[string]string, fn Function) *ast.CallExpr {
	var call *ast.CallExpr

	for _, decl := range f.Decls {
		d, ok := decl.(*ast.FuncDecl)
		if !ok || d.Body == nil || d.Recv != nil || d.Name.Name != "init" {
			continue
		}

		ast.Inspect(d.Body, func(n ast.Node) bool {
			if call != nil {
				return false
			}

			if c, ok := n.(*ast.CallExpr); ok && calls(c, imported, fn) {
				call = c
			}

			return call == nil
		})
	}

	return call
}

// arguments returns the variables call, a call of fn in a file of the package
// importPath, sets fields, and those of optional it sets, of its one struct literal to.
func arguments(
	fset *token.FileSet, call *ast.CallExpr, importPath string,
	imported map[string]string, fn Function, fields, optional []string,
) (map[string]Reference, error) {
	where := fset.Position(call.Pos()).String()

	if len(call.Args) != 1 {
		return nil, fmt.Errorf("%s: %s takes one value to read fields of", where, fn.Name)
	}

	arg := call.Args[0]
	if u, ok := arg.(*ast.UnaryExpr); ok && u.Op == token.AND {
		arg = u.X
	}

	lit, ok := arg.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("%s: %s registers no struct literal", where, fn.Name)
	}

	set := map[string]Reference{}

	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}

		key, ok := kv.Key.(*ast.Ident)
		if !ok || !slices.Contains(fields, key.Name) && !slices.Contains(optional, key.Name) {
			continue
		}

		ref, ok := reference(kv.Value, importPath, imported)
		if !ok {
			return nil, fmt.Errorf(
				"%s: %s sets %s to no package-level variable a declaration can name",
				fset.Position(kv.Pos()), fn.Name, key.Name)
		}

		set[key.Name] = ref
	}

	for _, field := range fields {
		if _, ok := set[field]; !ok {
			return nil, fmt.Errorf("%s: %s sets no %s", where, fn.Name, field)
		}
	}

	return set, nil
}

// imports returns the import path of each package the Go file f, named file,
// imports, by the name the file refers to it as.
func imports(file string, f *ast.File) (map[string]string, error) {
	imported := map[string]string{}

	for _, spec := range f.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("parse %s: import %s: %w", file, spec.Path.Value, err)
		}

		imported[localName(spec, importPath)] = importPath
	}

	return imported, nil
}

// calls reports whether c calls fn, as name.Function through an import.
func calls(c *ast.CallExpr, imported map[string]string, fn Function) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	x, ok := sel.X.(*ast.Ident)

	return ok && imported[x.Name] == fn.Package && sel.Sel.Name == fn.Name
}

// reference returns the exported package-level variable e names, in the
// package importPath when e is a bare name, or in an imported package.
func reference(e ast.Expr, importPath string, imported map[string]string) (Reference, bool) {
	switch v := e.(type) {
	case *ast.Ident:
		return Reference{Package: importPath, Name: v.Name}, ast.IsExported(v.Name)
	case *ast.SelectorExpr:
		x, ok := v.X.(*ast.Ident)
		if !ok || imported[x.Name] == "" {
			return Reference{}, false
		}

		return Reference{Package: imported[x.Name], Name: v.Sel.Name}, ast.IsExported(v.Sel.Name)
	default:
		return Reference{}, false
	}
}
