// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registration

import (
	"context"
	"fmt"
	"path"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"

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

// importLine matches a line of a Go file that imports a package, alone or in
// an import block, by any name: the quoted import path is its last group.
var importLine = regexp.MustCompile(
	`^\s*(?:import\s+)?(?:[A-Za-z_][A-Za-z0-9_]*\s+|[._]\s+)?"([^"]+)"\s*(?://.*)?$`,
)

// Importers returns the directories of the Go packages of source that import
// the package importPath, directly or through other packages of source, its
// own directory left out. Only a package of source can import another of
// source, so the closure is exact without reading anything outside it. It
// reads each import line, whatever build constraint its file carries, so it
// errs on the side of a package that imports; a test's files are left out.
func Importers(ctx context.Context, source tree.Tree, importPath string) (map[string]bool, error) {
	modules, err := goModules(ctx, source)
	if err != nil {
		return nil, err
	}

	paths := make([]string, 0, len(modules))
	for p := range modules {
		paths = append(paths, regexp.QuoteMeta(p))
	}

	slices.Sort(paths)

	matches, err := source.Search(ctx, `"(`+strings.Join(paths, "|")+`)(/[^"]*)?"`, goSources)
	if err != nil {
		return nil, fmt.Errorf("find the imports of the workspace's packages: %w", err)
	}

	// importedBy holds, by a package's directory, the directories of the
	// packages that import it.
	importedBy := map[string][]string{}

	for _, m := range matches {
		if strings.HasSuffix(m.File, testSuffix) {
			continue
		}

		for line := range strings.Lines(m.Lines) {
			sub := importLine.FindStringSubmatch(line)
			if sub == nil {
				continue
			}

			if dir, ok := dirOf(modules, sub[1]); ok {
				importedBy[dir] = append(importedBy[dir], path.Dir(m.File))
			}
		}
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
	best := ""

	for p := range modules {
		if (importPath == p || strings.HasPrefix(importPath, p+"/")) && len(p) > len(best) {
			best = p
		}
	}

	if best == "" {
		return "", false
	}

	return path.Join(modules[best], strings.TrimPrefix(importPath, best)), true
}
