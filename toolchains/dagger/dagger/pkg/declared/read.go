// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// functions returns what each of functions declares it reads and writes, by
// its name, <module>/<function>: functions holds the directory of each
// one's module, and source the workspace's files.
func functions(
	ctx context.Context, source *core.Directory, functions map[string]string,
) (ownership.Generators, error) {
	mods, err := source.Glob(ctx, workspace.GoMods)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", workspace.GoMods, err)
	}

	read := func(file string) (string, error) { return source.File(file).Contents(ctx) }
	list := func(dir string) ([]string, error) { return source.Directory(dir).Glob(ctx, "*.go") }

	return declared(read, list, mods, functions)
}

// declared is functions over read, which reads a file of the workspace, list,
// which lists the Go files of a directory, and mods, the workspace's go.mod
// files. A check or generator Foo declares its Files in a package-level
// variable, fooFiles, of its module's package; one that declares none is left
// out. Its outputs in its module are joined to the module's directory.
//
// A declaration is read from source, not run, so it is known before anything
// is built: it may use literals, constants and package-level variables, of
// its own package or another of the workspace, joined with +, append and
// slices.Concat, and the workspace package's Part constructors.
func declared(
	read func(string) (string, error), list func(string) ([]string, error),
	mods []string, functions map[string]string,
) (ownership.Generators, error) {
	e := &evaluator{
		read: read, list: list, fset: token.NewFileSet(),
		modules: map[string]string{}, pkgs: map[string]*pkg{},
	}
	for _, mod := range mods {
		contents, err := read(mod)
		if err != nil {
			return nil, err
		}

		e.modules[modfile.ModulePath([]byte(contents))] = path.Dir(mod)
	}

	out := ownership.Generators{}

	for _, name := range slices.Sorted(maps.Keys(functions)) {
		dir := functions[name]

		_, fn, ok := strings.Cut(name, "/")
		if !ok {
			return nil, fmt.Errorf("%s names no function of a module", name)
		}

		p, err := e.load(dir)
		if err != nil {
			return nil, err
		}

		v, ok := p.vars[filesVar(fn)]
		if !ok {
			continue
		}

		val, err := e.evalTo(p, v.file, v.expr, filesType)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		files, _ := reflect.TypeAssert[workspace.Files](val)
		out[name] = files.InDir(dir)
	}

	return out, nil
}

// filesVar returns the name of the variable that declares the Files of the
// function Dagger names fn: project-readmes gives projectReadmesFiles, and the
// check of a collection's members, such as modules/lint, modulesLintFiles.
func filesVar(fn string) string {
	var b strings.Builder

	upper := false

	for _, r := range fn {
		switch {
		case r == '-' || r == '/':
			upper = true
		case upper:
			b.WriteString(strings.ToUpper(string(r)))

			upper = false
		default:
			b.WriteRune(r)
		}
	}

	return b.String() + "Files"
}

// evaluator reads declarations from the workspace's Go source.
type evaluator struct {
	read    func(string) (string, error)
	list    func(string) ([]string, error)
	fset    *token.FileSet
	modules map[string]string // each Go module's directory, by its path
	pkgs    map[string]*pkg   // by directory
}

// pkg is a package's top-level constants and variables, by name. self is
// whether it is the workspace package, whose builtins are its own.
type pkg struct {
	dir  string
	self bool
	vars map[string]spec
}

// spec is the expression a constant or variable is declared with, in file.
type spec struct {
	file *ast.File
	expr ast.Expr
	typ  ast.Expr
}

var (
	filesType  = reflect.TypeFor[workspace.Files]()
	stringType = reflect.TypeFor[string]()
)

// named are the types a declaration may name, by name: string and bool, and
// the workspace package's Files and Output, of which a slice is a type too.
var named = map[string]reflect.Type{
	"string": stringType,
	"bool":   reflect.TypeFor[bool](),
	"Files":  filesType,
	"Output": reflect.TypeFor[workspace.Output](),
}

// self is the workspace package's import path, whose builtins are its own
// values, not read from source.
var self = filesType.PkgPath()

// builtins are the workspace package's values a declaration uses, by name: the
// output kinds, which iota numbers, and the Part constructors, which are run.
var builtins = map[string]any{
	"Exclusive":     workspace.Exclusive,
	"Shared":        workspace.Shared,
	"SourceSetters": workspace.SourceSetters,
	"FileSetters":   workspace.FileSetters,
	"Regions":       workspace.Regions,
	"Field":         workspace.Field,
	"Layout":        workspace.Layout,
	"GoRequires":    workspace.GoRequires,
	"GoReplaces":    workspace.GoReplaces,
	"Tidy":          workspace.Tidy,
	"PinLines":      workspace.PinLines,
	"TOMLKeys":      workspace.TOMLKeys,
	"Cleanup":       workspace.Cleanup,
	"Seed":          workspace.Seed,

	"Replaces": workspace.Replaces,
}

// load returns the package in dir, parsed once.
func (e *evaluator) load(dir string) (*pkg, error) {
	if p, ok := e.pkgs[dir]; ok {
		return p, nil
	}

	files, err := e.list(dir)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}

	selfDir, _ := e.dirOf(self)
	p := &pkg{dir: dir, self: dir == selfDir, vars: map[string]spec{}}

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}

		file := path.Join(dir, f)

		contents, err := e.read(file)
		if err != nil {
			return nil, err
		}

		parsed, err := parser.ParseFile(e.fset, file, contents, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		addSpecs(p, parsed)
	}

	e.pkgs[dir] = p

	return p, nil
}

// addSpecs adds the top-level constants and variables of file to p.
func addSpecs(p *pkg, file *ast.File) {
	for _, d := range file.Decls {
		gen, ok := d.(*ast.GenDecl)
		if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
			continue
		}

		for _, s := range gen.Specs {
			vs, ok := s.(*ast.ValueSpec)
			if !ok {
				continue
			}

			for i, name := range vs.Names {
				var expr ast.Expr
				if i < len(vs.Values) {
					expr = vs.Values[i]
				}

				p.vars[name.Name] = spec{file: file, expr: expr, typ: vs.Type}
			}
		}
	}
}

// dirOf returns the directory of the package at importPath, in the module
// whose path is its longest prefix.
func (e *evaluator) dirOf(importPath string) (string, bool) {
	best := ""
	for mod := range e.modules {
		if (importPath == mod || strings.HasPrefix(importPath, mod+"/")) && len(mod) > len(best) {
			best = mod
		}
	}

	if best == "" {
		return "", false
	}

	return path.Join(e.modules[best], strings.TrimPrefix(importPath, best)), true
}

// imported returns the import path file names name by.
func imported(file *ast.File, name string) (string, bool) {
	for _, imp := range file.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}

		local := path.Base(p)
		if imp.Name != nil {
			local = imp.Name.Name
		}

		if local == name {
			return p, true
		}
	}

	return "", false
}

// errAt returns an error at x for a declaration that steps outside what
// declared reads.
func (e *evaluator) errAt(x ast.Node, format string, args ...any) error {
	return fmt.Errorf("%s: %s", e.fset.Position(x.Pos()), fmt.Sprintf(format, args...))
}

// evalTo returns x, in p's file, as a value of type t: a composite literal
// takes its type from t, so an element's or field's may be left out.
func (e *evaluator) evalTo(
	p *pkg, file *ast.File, x ast.Expr, t reflect.Type,
) (reflect.Value, error) {
	if lit, ok := x.(*ast.CompositeLit); ok {
		return e.composite(p, file, lit, t)
	}

	v, err := e.eval(p, file, x)
	if err != nil {
		return reflect.Value{}, err
	}

	if !v.Type().AssignableTo(t) {
		return reflect.Value{}, e.errAt(x, "%s is a %s, not a %s", types.ExprString(x), v.Type(), t)
	}

	return v, nil
}

// composite returns lit as a value of type t, a slice or a struct.
func (e *evaluator) composite(
	p *pkg, file *ast.File, lit *ast.CompositeLit, t reflect.Type,
) (reflect.Value, error) {
	switch {
	case t.Kind() == reflect.Slice:
		out := reflect.MakeSlice(t, 0, len(lit.Elts))
		for _, elt := range lit.Elts {
			v, err := e.evalTo(p, file, elt, t.Elem())
			if err != nil {
				return reflect.Value{}, err
			}

			out = reflect.Append(out, v)
		}

		return out, nil
	case t.Kind() == reflect.Struct:
		out := reflect.New(t).Elem()

		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)

			key, isIdent := kv.Key.(*ast.Ident)
			if !ok || !isIdent {
				return reflect.Value{}, e.errAt(elt, "a %s is declared with its fields named", t)
			}

			f, ok := t.FieldByName(key.Name)
			if !ok || !f.IsExported() {
				return reflect.Value{}, e.errAt(key, "a %s has no field %s", t, key.Name)
			}

			v, err := e.evalTo(p, file, kv.Value, f.Type)
			if err != nil {
				return reflect.Value{}, err
			}

			out.FieldByIndex(f.Index).Set(v)
		}

		return out, nil
	default:
		return reflect.Value{}, e.errAt(lit, "a %s is no composite literal", t)
	}
}

// typeOf returns the type x names: string, bool, []string, Files, Output or
// []Output, by name, in the workspace package or through an import of it.
func typeOf(file *ast.File, x ast.Expr) (reflect.Type, bool) {
	switch x := x.(type) {
	case *ast.Ident:
		t, ok := named[x.Name]

		return t, ok
	case *ast.SelectorExpr:
		pkgName, ok := x.X.(*ast.Ident)
		if !ok {
			return nil, false
		}

		if p, ok := imported(file, pkgName.Name); !ok || p != self {
			return nil, false
		}

		return typeOf(file, x.Sel)
	case *ast.ArrayType:
		if x.Len != nil {
			return nil, false
		}

		elem, ok := typeOf(file, x.Elt)
		if !ok {
			return nil, false
		}

		return reflect.SliceOf(elem), true
	}

	return nil, false
}

// eval returns the value of x, in p's file, which carries its own type.
func (e *evaluator) eval(p *pkg, file *ast.File, x ast.Expr) (reflect.Value, error) {
	switch x := x.(type) {
	case *ast.ParenExpr:
		return e.eval(p, file, x.X)
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			break
		}

		s, err := strconv.Unquote(x.Value)
		if err != nil {
			return reflect.Value{}, err
		}

		return reflect.ValueOf(s), nil
	case *ast.CompositeLit:
		t, ok := typeOf(file, x.Type)
		if !ok {
			break
		}

		return e.composite(p, file, x, t)
	case *ast.Ident:
		return e.ident(p, x.Name)
	case *ast.SelectorExpr:
		return e.selector(file, x)
	case *ast.BinaryExpr:
		return e.binary(p, file, x)
	case *ast.CallExpr:
		return e.call(p, file, x)
	}

	return reflect.Value{}, e.errAt(x, "%s is none of what a declaration may use: "+
		"literals, constants, package-level variables, +, append, slices.Concat and "+
		"the workspace package's Part constructors", types.ExprString(x))
}

// ident returns the value of the identifier name in p.
func (e *evaluator) ident(p *pkg, name string) (reflect.Value, error) {
	switch name {
	case "true":
		return reflect.ValueOf(true), nil
	case "false":
		return reflect.ValueOf(false), nil
	}

	if p.self {
		if v, ok := builtins[name]; ok {
			return reflect.ValueOf(v), nil
		}
	}

	s, ok := p.vars[name]
	if !ok {
		return reflect.Value{}, fmt.Errorf("%s declares no constant or variable %s", p.dir, name)
	}

	if s.expr == nil {
		return reflect.Value{}, fmt.Errorf("%s declares %s with no value", p.dir, name)
	}

	if s.typ != nil {
		t, ok := typeOf(s.file, s.typ)
		if !ok {
			return reflect.Value{}, fmt.Errorf("%s declares %s with a type a declaration "+
				"cannot use", p.dir, name)
		}

		return e.evalTo(p, s.file, s.expr, t)
	}

	return e.eval(p, s.file, s.expr)
}

// selector returns the value of x, a constant, variable or function of an
// imported package.
func (e *evaluator) selector(file *ast.File, x *ast.SelectorExpr) (reflect.Value, error) {
	pkgName, ok := x.X.(*ast.Ident)
	if !ok {
		return reflect.Value{}, e.errAt(x, "%s is no name of an imported package", types.ExprString(x))
	}

	importPath, ok := imported(file, pkgName.Name)
	if !ok {
		return reflect.Value{}, e.errAt(x, "no package %s is imported", pkgName.Name)
	}

	if importPath == self {
		if v, found := builtins[x.Sel.Name]; found {
			return reflect.ValueOf(v), nil
		}
	}

	dir, ok := e.dirOf(importPath)
	if !ok {
		return reflect.Value{}, e.errAt(x, "%s is no package of the workspace", importPath)
	}

	p, err := e.load(dir)
	if err != nil {
		return reflect.Value{}, err
	}

	return e.ident(p, x.Sel.Name)
}

// binary returns x, which joins two strings with +.
func (e *evaluator) binary(p *pkg, file *ast.File, x *ast.BinaryExpr) (reflect.Value, error) {
	if x.Op != token.ADD {
		return reflect.Value{}, e.errAt(x, "%s joins with %s, not +", types.ExprString(x), x.Op)
	}

	var parts [2]string

	for i, side := range []ast.Expr{x.X, x.Y} {
		v, err := e.evalTo(p, file, side, stringType)
		if err != nil {
			return reflect.Value{}, err
		}

		parts[i] = v.String()
	}

	return reflect.ValueOf(parts[0] + parts[1]), nil
}

// call returns the value of x: append, slices.Concat, or a Part constructor.
func (e *evaluator) call(p *pkg, file *ast.File, x *ast.CallExpr) (reflect.Value, error) {
	args := make([]reflect.Value, 0, len(x.Args))
	for _, a := range x.Args {
		v, err := e.eval(p, file, a)
		if err != nil {
			return reflect.Value{}, err
		}

		args = append(args, v)
	}

	spread := x.Ellipsis.IsValid()
	switch fn := x.Fun.(type) {
	case *ast.Ident:
		if fn.Name == "append" && len(args) > 0 {
			return appended(args, spread)
		}

		if v, ok := builtins[fn.Name]; ok && p.self {
			return construct(reflect.ValueOf(v), args, spread), nil
		}
	case *ast.SelectorExpr:
		if v, ok := importedCall(file, fn, args, spread); ok {
			return v, nil
		}
	}

	return reflect.Value{}, e.errAt(x, "%s calls what a declaration may not: only "+
		"append, slices.Concat and the workspace package's Part constructors", types.ExprString(x))
}

// importedCall returns the value of a call of fn, a function of a package file
// imports, with args, the last spread with spread: slices.Concat, or a Part
// constructor of the workspace package. It returns false for any other
// function.
func importedCall(
	file *ast.File, fn *ast.SelectorExpr, args []reflect.Value, spread bool,
) (reflect.Value, bool) {
	pkgName, _ := fn.X.(*ast.Ident)
	if pkgName == nil {
		return reflect.Value{}, false
	}

	importPath, _ := imported(file, pkgName.Name)
	switch {
	case importPath == "slices" && fn.Sel.Name == "Concat" && len(args) > 0:
		out := reflect.MakeSlice(args[0].Type(), 0, 0)
		for _, a := range args {
			out = reflect.AppendSlice(out, a)
		}

		return out, true
	case importPath == self:
		if v, ok := builtins[fn.Sel.Name]; ok && reflect.TypeOf(v).Kind() == reflect.Func {
			return construct(reflect.ValueOf(v), args, spread), true
		}
	}

	return reflect.Value{}, false
}

// appended returns append(args...), or append(args[0], args[1]...) with spread.
func appended(args []reflect.Value, spread bool) (reflect.Value, error) {
	if spread {
		if len(args) != 2 {
			return reflect.Value{}, errors.New("append with ... takes two arguments")
		}

		return reflect.AppendSlice(args[0], args[1]), nil
	}

	return reflect.Append(args[0], args[1:]...), nil
}

// construct calls fn, a Part constructor, with args, the last spread with
// spread.
func construct(fn reflect.Value, args []reflect.Value, spread bool) reflect.Value {
	if spread {
		return fn.CallSlice(args)[0]
	}

	return fn.Call(args)[0]
}
