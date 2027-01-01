// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// declaringModules are the go.mod files whose module paths tell which directory
// of the workspace a declaration's import path names, since a declaration is
// read from its source.
const declaringModules = "**/go.mod"

// evaluator reads declarations from the workspace's Go source.
type evaluator struct {
	read    func(string) (string, error)
	list    func(string) ([]string, error)
	fset    *token.FileSet
	modules map[string]string // each Go module's directory, by its path
	pkgs    map[string]*pkg   // by directory
	reading map[string]bool   // the constants and variables being read, as dir.name
}

// pkg is a package's top-level constants and variables, by name, and the
// names of the functions it declares that return a Part, of the files its build
// includes. leftOut is the file of each constant and variable that a file the build
// leaves out declares. self is whether it is the declaration package, whose
// output kinds are its own.
type pkg struct {
	dir        string
	importPath string
	self       bool
	vars       map[string]spec
	parts      map[string]bool
	leftOut    map[string]string
	// takes is, by the name of each exported function and method, whether one of
	// that name takes something of the workspace.
	takes map[string]bool
}

// spec is the expression a constant or variable is declared with, in file.
type spec struct {
	file *ast.File
	expr ast.Expr
	typ  ast.Expr
}

// functions returns what each of functions declares it reads and writes, by
// its name, <module>/<function>: functions holds the directory of each
// one's module, and source the workspace's files. given is what the DataFile of the
// workspace that installs them states, as dataOf takes it.
func functions(
	ctx context.Context, source tree.Tree, functions map[string]string, given map[string]stated,
) (ownership.Declarations, error) {
	e, err := evaluatorOf(ctx, source)
	if err != nil {
		return nil, err
	}

	out, err := e.declared(functions)
	if err != nil {
		return nil, err
	}

	if err := withData(ctx, source, functions, given, out); err != nil {
		return nil, err
	}

	return out, nil
}

// evaluatorOf returns the evaluator of the declarations in source.
func evaluatorOf(ctx context.Context, source tree.Tree) (*evaluator, error) {
	mods, err := source.Glob(ctx, declaringModules)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", declaringModules, err)
	}

	read := func(file string) (string, error) { return source.Contents(ctx, file) }
	list := func(dir string) ([]string, error) { return goFiles(ctx, source, dir) }

	return newEvaluator(read, list, mods)
}

// goFiles returns the names of the Go files in dir of source, each relative to
// dir.
func goFiles(ctx context.Context, source tree.Tree, dir string) ([]string, error) {
	found, err := source.Glob(ctx, path.Join(tree.Exactly(dir), "*.go"))
	if err != nil {
		return nil, fmt.Errorf("list the Go files of %s: %w", dir, err)
	}

	names := make([]string, 0, len(found))
	for _, f := range found {
		if dir != "." {
			f = strings.TrimPrefix(f, dir+"/")
		}

		names = append(names, f)
	}

	return names, nil
}

// newEvaluator returns the evaluator of the declarations of a workspace whose files
// read and list read, and whose go.mod files are mods.
func newEvaluator(
	read func(string) (string, error), list func(string) ([]string, error), mods []string,
) (*evaluator, error) {
	if err := model.RefusedParts(); err != nil {
		return nil, err
	}

	e := &evaluator{
		read: read, list: list, fset: token.NewFileSet(),
		modules: map[string]string{}, pkgs: map[string]*pkg{}, reading: map[string]bool{},
	}
	for _, mod := range mods {
		contents, err := read(mod)
		if err != nil {
			return nil, err
		}

		e.modules[modfile.ModulePath([]byte(contents))] = path.Dir(mod)
	}

	return e, nil
}

// declared is functions over read, which reads a file of the workspace, list,
// which lists the Go files of a directory, and mods, the workspace's go.mod
// files. A check or generator Foo declares its Files in a package-level
// variable, fooFiles, of its module's package, as ownFiles finds it; one that
// declares none is left out.
//
// It reads the files the engine builds the module from, as built returns them. One
// that declares its Files only in a file that build leaves out is an error, since
// what it reads and writes would otherwise have no owner, and nothing would say so.
//
// A declaration is read from source, not run, so it is known before anything
// is built: it may use literals, constants and package-level variables, of
// its own package or another of the workspace, joined with +, append and
// slices.Concat, and the Part constructors registered with the declaration
// package, its own and those of the packages that own other kinds of part,
// which this process must import.
func (e *evaluator) declared(functions map[string]string) (ownership.Declarations, error) {
	out := ownership.Declarations{}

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

		files, err := p.ownFiles(fn)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		if files == "" {
			continue
		}

		v := p.vars[files]
		if v.expr == nil {
			return nil, fmt.Errorf("%s: %s declares %s with no value", name, dir, files)
		}

		val, err := e.evalTo(p, v.file, v.expr, filesType)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		declares, _ := reflect.TypeAssert[model.Files](val)
		if err := matchable(declares); err != nil {
			return nil, fmt.Errorf("%s %w", name, err)
		}

		out[name] = declares
	}

	return out, nil
}

// matchable returns an error naming each pattern of files that can match no file as it is
// written, which would read as one that no change affects.
func matchable(files model.Files) error {
	if braced := files.Braced(); len(braced) > 0 {
		return fmt.Errorf("reads %s, but Dagger's include patterns do not expand "+
			"braces, so each matches nothing: list each path instead", strings.Join(braced, ", "))
	}

	if misplaced := files.Misplaced(); len(misplaced) > 0 {
		return fmt.Errorf("names %s, which matches no file: write each path from the root of the "+
			"workspace, with no slash before it, and ** for every file", strings.Join(misplaced, ", "))
	}

	if files.OnlyLeavesOut() {
		return fmt.Errorf("reads %s alone, which leaves files out of none: say first which it "+
			"reads, as **", strings.Join(files.Inputs, ", "))
	}

	return nil
}

// ownFiles returns the name of the variable of p that declares the Files of the
// function Dagger names fn, or "" when none does: emptyDirectoriesFiles for
// empty-directories. The check of a collection's items, such as modules/lint, reads
// what its collection, modules, declares, modulesFiles, since the collection makes
// each item from what it reads: no variable of its own can drift from it. A variable
// that a file the build leaves out declares is an error, and so are two of one name.
func (p *pkg) ownFiles(fn string) (string, error) {
	collection, _, _ := strings.Cut(fn, "/")

	var found []string

	for name := range p.vars {
		if named(name, collection+"Files") {
			found = append(found, name)
		}
	}

	if len(found) > 1 {
		slices.Sort(found)

		return "", fmt.Errorf("%s declares its Files more than once: %s",
			p.dir, strings.Join(found, ", "))
	}

	if len(found) == 1 {
		return found[0], nil
	}

	for name, file := range p.leftOut {
		if named(name, collection+"Files") {
			return "", fmt.Errorf("%s declares %s, but the engine's build of the module "+
				"leaves that file out", file, name)
		}
	}

	return "", nil
}

// named reports whether identifier, a Go one, is what Dagger names fn. Dagger drops the
// case of an initialism, as exported-api for ExportedAPI and sbomscan for SBOMScan, and
// parts a number from what is before it, so only the letters and digits tell.
func named(identifier, fn string) bool {
	return strings.EqualFold(identifier, strings.ReplaceAll(fn, "-", ""))
}

// undeclared returns what a check of functions that declares no Files reads, by its
// name, and leaves out one that does: nothing when it shows in its module's source that
// it takes nothing of the workspace, and otherwise every file and the Git history, since
// nothing says which. functions are as declared takes them.
func (e *evaluator) undeclared(
	functions map[string]string, declares ownership.Declarations,
) (ownership.Declarations, error) {
	out := ownership.Declarations{}

	for name, dir := range functions {
		if _, ok := declares[name]; ok {
			continue
		}

		p, err := e.load(dir)
		if err != nil {
			return nil, err
		}

		_, fn, _ := strings.Cut(name, "/")

		out[name] = model.Files{}
		if !p.takesNothing(fn) {
			out[name] = model.Files{Inputs: slices.Clone(model.AllFiles), History: true}
		}
	}

	return out, nil
}

// takesNothing reports whether p shows that the check Dagger names fn is given nothing
// of the workspace: p declares each function on the way to it, and none of them, nor
// the module's New, takes a workspace or has an argument that Dagger fills from one.
func (p *pkg) takesNothing(fn string) bool {
	for part := range strings.SplitSeq(fn, "/") {
		found := false

		for name, takes := range p.takes {
			if named(name, part) {
				if takes {
					return false
				}

				found = true
			}
		}

		if !found {
			return false
		}
	}

	return !p.takes["New"]
}

var (
	filesType  = reflect.TypeFor[model.Files]()
	stringType = reflect.TypeFor[string]()
)

// namedTypes are the types a declaration may name, by name: string and bool, and
// the declaration package's Files and Output, which are the model's, and of
// which a slice is a type too.
var namedTypes = map[string]reflect.Type{
	"string": stringType,
	"bool":   reflect.TypeFor[bool](),
	"Files":  filesType,
	"Output": reflect.TypeFor[model.Output](),
}

// self is the import path of the declaration package, which a module declares
// its files through: the package above its model's, whose Files are the
// model's. Its output kinds are the model's values, not read from source.
var self = path.Dir(filesType.PkgPath())

// outputKinds are the declaration package's output kinds, the model's, which
// iota numbers, by name.
var outputKinds = map[string]model.OutputKind{
	"Exclusive": model.Exclusive,
	"Shared":    model.Shared,
}

// built reports whether the build of a module includes file, a Go file with contents,
// by its name and its build constraint, as go/build reads them. The build is the one
// the engine runs a module from: for Linux, on the architecture this process runs on,
// without cgo and with no tags of its own.
func built(file, contents string) (bool, error) {
	engine := build.Default
	engine.GOOS = "linux"
	engine.CgoEnabled = false
	engine.OpenFile = func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(contents)), nil
	}

	matched, err := engine.MatchFile(path.Split(file))
	if err != nil {
		return false, fmt.Errorf("read the build constraints: %w", err)
	}

	return matched, nil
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

	importPath := e.importPathOf(dir)
	p := &pkg{
		dir: dir, importPath: importPath, self: importPath == self,
		vars: map[string]spec{}, parts: map[string]bool{}, leftOut: map[string]string{},
		takes: map[string]bool{},
	}

	// others are the constants and variables of the files the build leaves out.
	others := &pkg{
		vars: map[string]spec{}, parts: map[string]bool{}, takes: map[string]bool{},
	}

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}

		file := path.Join(dir, f)

		contents, err := e.read(file)
		if err != nil {
			return nil, err
		}

		included, err := built(file, contents)
		if err != nil {
			return nil, fmt.Errorf("read the build constraint of %s: %w", file, err)
		}

		parsed, err := parser.ParseFile(e.fset, file, contents,
			parser.ParseComments|parser.SkipObjectResolution)

		switch {
		case included && err != nil:
			return nil, fmt.Errorf("parse %s: %w", file, err)
		case included:
			addSpecs(p, parsed)
		case err == nil:
			// A file left out need not parse, since nothing builds it.
			addSpecs(others, parsed)
		}
	}

	for name, s := range others.vars {
		p.leftOut[name] = e.fset.Position(s.file.Package).Filename
	}

	e.pkgs[dir] = p

	return p, nil
}

// addSpecs adds the top-level constants and variables of file to p, and the
// names of its functions that return a Part.
func addSpecs(p *pkg, file *ast.File) {
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			p.takes[fn.Name.Name] = p.takes[fn.Name.Name] || takesWorkspace(file, fn)

			if returnsPart(p, file, fn) {
				p.parts[fn.Name.Name] = true
			}
		}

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

// takesWorkspace reports whether Dagger gives fn, of file, something of the workspace: an
// argument that is a Workspace, or one that a path of the workspace is the default of.
func takesWorkspace(file *ast.File, fn *ast.FuncDecl) bool {
	params := fn.Type.Params

	// The parser leaves an argument's comment to the file.
	defaulted := slices.ContainsFunc(file.Comments, func(c *ast.CommentGroup) bool {
		return params.Pos() < c.Pos() && c.End() <= params.End() &&
			strings.Contains(c.Text(), "+defaultPath")
	})

	return defaulted || slices.ContainsFunc(params.List, func(field *ast.Field) bool {
		t := field.Type
		if star, ok := t.(*ast.StarExpr); ok {
			t = star.X
		}

		if selected, ok := t.(*ast.SelectorExpr); ok {
			t = selected.Sel
		}

		id, ok := t.(*ast.Ident)

		return ok && id.Name == "Workspace"
	})
}

// returnsPart reports whether fn, of p's file, is an exported function, not a
// method, that returns a Part of the declaration package and nothing else.
func returnsPart(p *pkg, file *ast.File, fn *ast.FuncDecl) bool {
	res := fn.Type.Results
	if fn.Recv != nil || !fn.Name.IsExported() || res == nil || len(res.List) != 1 ||
		len(res.List[0].Names) > 1 {
		return false
	}

	switch t := res.List[0].Type.(type) {
	case *ast.Ident:
		return p.self && t.Name == "Part"
	case *ast.SelectorExpr:
		pkgName, ok := t.X.(*ast.Ident)
		if !ok || t.Sel.Name != "Part" {
			return false
		}

		importPath, ok := imported(file, pkgName.Name)

		return ok && importPath == self
	}

	return false
}

// importPathOf returns the import path of the package in dir, in the module
// whose directory is the deepest that holds it, or "" when none does.
func (e *evaluator) importPathOf(dir string) string {
	best, depth := "", -1

	for mod, modDir := range e.modules {
		rel, ok := strings.CutPrefix(dir, modDir)

		d := len(modDir)
		if modDir == "." {
			rel, ok, d = dir, true, 0
		}

		if !ok || (rel != "" && !strings.HasPrefix(rel, "/")) {
			continue
		}

		if d > depth {
			best, depth = path.Join(mod, rel), d
		}
	}

	return best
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
			var key *ast.Ident

			kv, ok := elt.(*ast.KeyValueExpr)
			if ok {
				key, ok = kv.Key.(*ast.Ident)
			}

			if !ok {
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
// []Output, by name, in the declaration package or through an import of it.
func typeOf(file *ast.File, x ast.Expr) (reflect.Type, bool) {
	switch x := x.(type) {
	case *ast.Ident:
		t, ok := namedTypes[x.Name]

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
			return reflect.Value{}, fmt.Errorf("read the string %s: %w", x.Value, err)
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
		"the Part constructors registered with the declaration package", types.ExprString(x))
}

// ident returns the value of the identifier name in p. A constant or variable
// declared in terms of itself, as Go refuses, is an error, not an endless
// reading.
func (e *evaluator) ident(p *pkg, name string) (reflect.Value, error) {
	switch name {
	case "true":
		return reflect.ValueOf(true), nil
	case "false":
		return reflect.ValueOf(false), nil
	}

	if k, ok := outputKinds[name]; ok && p.self {
		return reflect.ValueOf(k), nil
	}

	s, ok := p.vars[name]
	if file, leftOut := p.leftOut[name]; !ok && leftOut {
		return reflect.Value{}, fmt.Errorf("%s declares %s, but the engine's build "+
			"leaves that file out", file, name)
	}

	if !ok {
		return reflect.Value{}, fmt.Errorf("%s declares no constant or variable %s", p.dir, name)
	}

	if s.expr == nil {
		return reflect.Value{}, fmt.Errorf("%s declares %s with no value", p.dir, name)
	}

	key := p.dir + "." + name
	if e.reading[key] {
		return reflect.Value{}, e.errAt(s.expr, "%s declares %s in terms of itself", p.dir, name)
	}

	e.reading[key] = true
	defer delete(e.reading, key)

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

	if k, found := outputKinds[x.Sel.Name]; found && importPath == self {
		return reflect.ValueOf(k), nil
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

// call returns the value of x: append, slices.Concat, or a registered Part
// constructor.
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
	at := e.callAt(x)

	var key model.PartKey

	switch fn := x.Fun.(type) {
	case *ast.Ident:
		if fn.Name == "append" && len(args) > 0 {
			return at(appended(args, spread))
		}

		key = model.PartKey{ImportPath: p.importPath, Name: fn.Name}
	case *ast.SelectorExpr:
		pkgName, _ := fn.X.(*ast.Ident)
		if pkgName == nil {
			break
		}

		importPath, _ := imported(file, pkgName.Name)
		if importPath == "slices" && fn.Sel.Name == "Concat" && len(args) > 0 {
			return at(concatenated(args))
		}

		key = model.PartKey{ImportPath: importPath, Name: fn.Sel.Name}
	}

	if constructor, ok := model.RegisteredPart(key); ok {
		return at(construct(constructor, args, spread))
	}

	if e.declaresPart(key) {
		return reflect.Value{}, e.errAt(x, "%s calls %s, a Part constructor no package this "+
			"process imports registers: register it from its package's init, and import "+
			"that package where declarations are read", types.ExprString(x), key)
	}

	return reflect.Value{}, e.errAt(x, "%s calls what a declaration may not: only "+
		"append, slices.Concat and the Part constructors registered with the workspace "+
		"package", types.ExprString(x))
}

// callAt returns a function that passes on the value a part of x's call
// returns, or puts the error it returns at x.
func (e *evaluator) callAt(x *ast.CallExpr) func(reflect.Value, error) (reflect.Value, error) {
	return func(v reflect.Value, err error) (reflect.Value, error) {
		if err != nil {
			return reflect.Value{}, e.errAt(x, "%s: %v", types.ExprString(x), err)
		}

		return v, nil
	}
}

// declaresPart reports whether the package of the workspace at key's import
// path declares a function by key's name that returns a Part.
func (e *evaluator) declaresPart(key model.PartKey) bool {
	dir, ok := e.dirOf(key.ImportPath)
	if !ok {
		return false
	}

	p, err := e.load(dir)

	return err == nil && p.parts[key.Name]
}

// concatenated returns slices.Concat(args...), and an error unless each of
// args is a slice of the same type.
func concatenated(args []reflect.Value) (reflect.Value, error) {
	t := args[0].Type()
	if t.Kind() != reflect.Slice {
		return reflect.Value{}, fmt.Errorf("slices.Concat takes slices, not a %s", t)
	}

	out := reflect.MakeSlice(t, 0, 0)
	for _, a := range args {
		if a.Type() != t {
			return reflect.Value{}, fmt.Errorf("slices.Concat takes slices of one type: "+
				"a %s and a %s", t, a.Type())
		}

		out = reflect.AppendSlice(out, a)
	}

	return out, nil
}

// appended returns append(args...), or append(args[0], args[1]...) with spread,
// and an error unless args[0] is a slice and the rest are what it holds.
func appended(args []reflect.Value, spread bool) (reflect.Value, error) {
	t := args[0].Type()
	if t.Kind() != reflect.Slice {
		return reflect.Value{}, fmt.Errorf("append takes a slice first, not a %s", t)
	}

	if spread {
		if len(args) != 2 {
			return reflect.Value{}, errors.New("append with ... takes two arguments")
		}

		if !args[1].Type().AssignableTo(reflect.SliceOf(t.Elem())) {
			return reflect.Value{}, fmt.Errorf("append cannot spread a %s into a %s",
				args[1].Type(), t)
		}

		return reflect.AppendSlice(args[0], args[1]), nil
	}

	for _, a := range args[1:] {
		if !a.Type().AssignableTo(t.Elem()) {
			return reflect.Value{}, fmt.Errorf("append cannot add a %s to a %s", a.Type(), t)
		}
	}

	return reflect.Append(args[0], args[1:]...), nil
}

// construct calls fn, a registered Part constructor, with args, the last
// spread with spread, and returns an error unless fn takes args.
func construct(fn reflect.Value, args []reflect.Value, spread bool) (reflect.Value, error) {
	if !takes(fn.Type(), args, spread) {
		return reflect.Value{}, fmt.Errorf("the arguments are not what a %s takes", fn.Type())
	}

	if spread {
		return fn.CallSlice(args)[0], nil
	}

	return fn.Call(args)[0], nil
}

// takes reports whether a function of type t takes args, the last spread with
// spread, as Go would compile the call.
func takes(t reflect.Type, args []reflect.Value, spread bool) bool {
	n := t.NumIn()

	variadic := t.IsVariadic() && !spread
	if (spread && !t.IsVariadic()) || (!variadic && len(args) != n) ||
		(variadic && len(args) < n-1) {
		return false
	}

	for i, a := range args {
		in := t.In(min(i, n-1))
		if variadic && i >= n-1 {
			in = in.Elem()
		}

		if !a.Type().AssignableTo(in) {
			return false
		}
	}

	return true
}
