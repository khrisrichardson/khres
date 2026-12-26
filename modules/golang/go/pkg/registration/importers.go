// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registration

import (
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"path"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// FunctionOf returns fn, a package-level function, as a Function: its
// package's import path and its name, as the Go runtime names it. A caller
// names a registry's function by the function itself, not by a string that
// could drift from it.
func FunctionOf(fn any) (Function, error) {
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return Function{}, fmt.Errorf("%T is not a function", fn)
	}

	f := runtime.FuncForPC(v.Pointer())
	if f == nil {
		return Function{}, fmt.Errorf("%T names no function the runtime knows", fn)
	}

	full := f.Name()

	slash := strings.LastIndex(full, "/")

	dot := strings.Index(full[slash+1:], ".")
	if dot < 0 {
		return Function{}, fmt.Errorf("%s names no package", full)
	}

	pkg, name := full[:slash+1+dot], full[slash+1+dot+1:]
	if strings.ContainsAny(name, ".") {
		return Function{}, fmt.Errorf("%s is not a package-level function", full)
	}

	return Function{Package: pkg, Name: name}, nil
}

// Importers returns the directories of the Go packages of source that import
// the package importPath, directly or through other packages of source, its
// own directory left out. Only a package of source can import another of
// source, so the closure is exact without reading anything outside it. It
// reads each import, whatever build constraint its file carries, so it errs on
// the side of a package that imports; a test's files are left out.
func Importers(ctx context.Context, source tree.Tree, importPath string) (map[string]bool, error) {
	modules, err := goModules(ctx, source)
	if err != nil {
		return nil, err
	}

	// importedBy holds, by a package's directory, the directories of the
	// packages that import it.
	importedBy := map[string][]string{}

	inBuild := func(file string) bool { return !strings.HasSuffix(file, testSuffix) }

	err = eachImport(ctx, source, modules, inBuild, func(file, importPath string) {
		if dir, ok := dirOf(modules, importPath); ok {
			importedBy[dir] = append(importedBy[dir], path.Dir(file))
		}
	})
	if err != nil {
		return nil, err
	}

	target, ok := dirOf(modules, importPath)
	if !ok {
		return nil, fmt.Errorf("%s is in no module of the workspace", importPath)
	}

	out := map[string]bool{}

	queue := []string{target}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]

		for _, importer := range importedBy[dir] {
			if importer != target && !out[importer] {
				out[importer] = true
				queue = append(queue, importer)
			}
		}
	}

	return out, nil
}

// Unrequired returns, by the directory of each Go module of source, the paths
// of the other modules of source its packages import and its go.mod does not
// require, its tests' imports among them, sorted: what go mod tidy would add.
// It reads each import, whatever build constraint its file carries, as tidying
// does, and leaves out the files the go command does, those below testdata or
// with a name, or a directory's, that starts with a dot or an underscore.
func Unrequired(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	modules, err := goModules(ctx, source)
	if err != nil {
		return nil, err
	}

	required, err := requirements(ctx, source, modules)
	if err != nil {
		return nil, err
	}

	// missing returns the module an import of the module in dir is of, when it
	// is another of modules that dir's go.mod does not require.
	missing := func(dir, importPath string) (string, bool) {
		p, ok := moduleOf(modules, importPath)

		return p, ok && modules[p] != dir && !required[dir][p]
	}

	read := func(file string) bool {
		dir, ok := holding(modules, path.Dir(file))

		return ok && !ignored(dir, file)
	}

	out := map[string][]string{}

	err = eachImport(ctx, source, modules, read, func(file, importPath string) {
		dir, _ := holding(modules, path.Dir(file))
		if p, ok := missing(dir, importPath); ok {
			out[dir] = append(out[dir], p)
		}
	})
	if err != nil {
		return nil, err
	}

	for dir, paths := range out {
		slices.Sort(paths)
		out[dir] = slices.Compact(paths)
	}

	return out, nil
}

// importsOf returns the path of each import of the Go file at file, the blank
// ones too, which share a name.
func importsOf(ctx context.Context, source tree.Tree, file string) ([]string, error) {
	contents, err := source.Contents(ctx, file)
	if err != nil {
		return nil, err
	}

	f, err := parser.ParseFile(token.NewFileSet(), file, contents, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	out := make([]string, 0, len(f.Imports))

	for _, spec := range f.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("parse %s: import %s: %w", file, spec.Path.Value, err)
		}

		out = append(out, importPath)
	}

	return out, nil
}

// requirements returns the module paths the go.mod of each of modules, the Go
// modules of source by their paths, requires, by the module's directory.
func requirements(
	ctx context.Context, source tree.Tree, modules map[string]string,
) (map[string]map[string]bool, error) {
	out := make(map[string]map[string]bool, len(modules))

	for _, dir := range modules {
		file := path.Join(dir, "go.mod")

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		mod, err := modfile.ParseLax(file, []byte(contents), nil)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		out[dir] = make(map[string]bool, len(mod.Require))
		for _, r := range mod.Require {
			out[dir][r.Mod.Path] = true
		}
	}

	return out, nil
}

// eachImport calls fn with each import of the Go files of source that name a package
// of modules, its Go modules by their paths, and that keep reports true of: the file
// and what it imports, in the order of the files. A file the go command leaves out may
// hold what does not parse, and then imports nothing.
func eachImport(
	ctx context.Context, source tree.Tree, modules map[string]string,
	keep func(file string) bool, fn func(file, importPath string),
) error {
	paths := make([]string, 0, len(modules))
	for p := range modules {
		paths = append(paths, regexp.QuoteMeta(p))
	}

	slices.Sort(paths)

	const quote = "[\"`]"

	matches, err := source.Search(
		ctx, quote+"("+strings.Join(paths, "|")+")(/[^\"`]*)?"+quote, goSources)
	if err != nil {
		return fmt.Errorf("find the files that name the workspace's packages: %w", err)
	}

	var files []string

	for _, m := range matches {
		if keep(m.File) {
			files = append(files, m.File)
		}
	}

	// The matches come sorted by file, and a file is read once.
	files = slices.Compact(files)

	var (
		wg       sync.WaitGroup
		imported = make([][]string, len(files))
		errs     = make([]error, len(files))
	)

	for i, file := range files {
		wg.Go(func() { imported[i], errs[i] = importsOf(ctx, source, file) })
	}

	wg.Wait()

	for i, file := range files {
		if errs[i] != nil {
			_, syntax := errors.AsType[scanner.ErrorList](errs[i])
			if dir, ok := holding(modules, path.Dir(file)); !syntax || !ok || !ignored(dir, file) {
				return errs[i]
			}
		}

		for _, importPath := range imported[i] {
			fn(file, importPath)
		}
	}

	return nil
}

// holding returns the innermost directory of modules, Go modules' directories by their
// paths, that is dir or lies above it.
func holding(modules map[string]string, dir string) (string, bool) {
	held := slices.Collect(maps.Values(modules))

	for d := dir; ; d = path.Dir(d) {
		if slices.Contains(held, d) {
			return d, true
		}

		if d == "." || d == "/" {
			return "", false
		}
	}
}

// ignored reports whether the go command leaves out file, of the module in
// dir: whether it, or a directory between them, has a name that starts with a
// dot or an underscore, or lies below testdata.
func ignored(dir, file string) bool {
	if dir != "." {
		file = strings.TrimPrefix(file, dir+"/")
	}

	return slices.ContainsFunc(strings.Split(file, "/"), func(name string) bool {
		return name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
	})
}

// goModules returns the directory of each Go module of source, by its module
// path.
func goModules(ctx context.Context, source tree.Tree) (map[string]string, error) {
	mods, err := source.Glob(ctx, "**/go.mod")
	if err != nil {
		return nil, fmt.Errorf("find go.mod files: %w", err)
	}

	out := map[string]string{}

	for _, mod := range mods {
		contents, err := source.Contents(ctx, mod)
		if err != nil {
			return nil, err
		}

		if p := modfile.ModulePath([]byte(contents)); p != "" {
			out[p] = path.Dir(mod)
		}
	}

	return out, nil
}

// dirOf returns the directory of the package importPath, in the innermost
// module of modules whose path is it or lies above it.
func dirOf(modules map[string]string, importPath string) (string, bool) {
	p, ok := moduleOf(modules, importPath)
	if !ok {
		return "", false
	}

	return path.Join(modules[p], strings.TrimPrefix(importPath, p)), true
}

// moduleOf returns the path of the innermost module of modules whose path is
// importPath or lies above it.
func moduleOf(modules map[string]string, importPath string) (string, bool) {
	best := ""

	for p := range modules {
		if (importPath == p || strings.HasPrefix(importPath, p+"/")) && len(p) > len(best) {
			best = p
		}
	}

	return best, best != ""
}
