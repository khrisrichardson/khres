// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
)

// daggerImports are the import paths of Dagger's code: its SDK, and the
// bindings each Dagger module generates for itself and its clients.
var daggerImports = []string{"dagger.io", "dagger"}

// goModules returns the workspace's Go modules, read once.
func (t *tables) goModules(ctx context.Context) ([]module.GoModule, error) {
	return t.goMods.get(func() ([]module.GoModule, error) {
		return module.GoModulesIn(ctx, t.source)
	})
}

// reachesDagger returns, for each package of the Go module m and each of its
// test variants, by import path, whether it depends on Dagger's code, directly
// or not, as go list -deps -test reports what it loads. A module's answer is
// read once, however many tables ask.
func (t *tables) reachesDagger(ctx context.Context, m module.GoModule) (map[string]bool, error) {
	return t.daggerReach.get(m.Path, func() (map[string]bool, error) {
		out, err := t.answers.Packages(ctx, m.Path)
		if err != nil {
			return nil, fmt.Errorf("list the packages of %s: %w", m.Path, err)
		}

		return golist.Reaches(out, daggerImports...)
	})
}

// plainGo reports whether the Go package in dir depends on none of Dagger's
// code, as reachesDagger finds for the module holding it.
func (t *tables) plainGo(ctx context.Context, dir string) (bool, error) {
	mods, err := t.goModules(ctx)
	if err != nil {
		return false, err
	}

	m, ok := moduleOf(mods, dir)
	if !ok {
		return false, fmt.Errorf("the Go package in %s lies in no Go module", dir)
	}

	reach, err := t.reachesDagger(ctx, m)
	if err != nil {
		return false, err
	}

	importPath := m.Module
	if dir != m.Path {
		importPath += "/" + strings.TrimPrefix(dir, m.Path+"/")
	}

	reaches, ok := reach[importPath]
	if !ok {
		return false, fmt.Errorf("go list does not list %s in %s", importPath, m.Path)
	}

	return !reaches, nil
}

// moduleOf returns the module of mods that holds dir: the innermost whose
// directory is dir or holds it.
func moduleOf(mods []module.GoModule, dir string) (module.GoModule, bool) {
	var found module.GoModule

	depth := -1

	for _, m := range mods {
		if m.Path != "." && dir != m.Path && !strings.HasPrefix(dir, m.Path+"/") {
			continue
		}

		d := 0
		if m.Path != "." {
			d = strings.Count(m.Path, "/") + 1
		}

		if d > depth {
			found, depth = m, d
		}
	}

	return found, depth >= 0
}

// gettingLibraries returns what gettingLibrary does of each of mods that holds one of the Go
// packages in dirs, each once.
func gettingLibraries(mods []module.GoModule, dirs []string) (string, error) {
	var (
		b    strings.Builder
		seen []string
	)

	for _, dir := range dirs {
		m, ok := moduleOf(mods, dir)
		if !ok {
			return "", fmt.Errorf("the Go package in %s lies in no Go module", dir)
		}

		if slices.Contains(seen, m.Path) {
			continue
		}

		seen = append(seen, m.Path)

		b.WriteString("\n" + gettingLibrary(&m, mods))
	}

	return b.String(), nil
}

// gettingLibrary returns, folded, the command by which another repository requires m, with
// each other of mods that m requires: go get takes the commit of m alone, and what joins m to
// the others here, their replace directives, holds in this repository only.
func gettingLibrary(m *module.GoModule, mods []module.GoModule) string {
	top, _, _ := strings.Cut(m.Path, "/")
	at := strings.TrimSuffix(m.Module, m.Path) + top

	get := []string{m.Module}

	for _, required := range slices.Sorted(slices.Values(m.Requires)) {
		if slices.ContainsFunc(mods, func(of module.GoModule) bool { return of.Module == required }) {
			get = append(get, required)
		}
	}

	for i, one := range get {
		if below, ok := strings.CutPrefix(one, at+"/"); ok {
			one = "$at/" + below
		}

		get[i] = `"` + one + `@$COMMIT"`
	}

	return mdtable.Folded("```bash\n# COMMIT is the one that a release's notes name.\nat="+at+
		"\ngo get "+strings.Join(get, " \\\n\t")+"\n```\n", "go get "+m.Path)
}

// plainGoTable returns a Markdown table of the workspace's Go modules that
// depend on none of Dagger's code, tests included, each linked from the
// README in dir: those that build and test with a Go toolchain alone. A
// Dagger module, or one under testdata, which no build reads, is left out.
func (t *tables) plainGoTable(ctx context.Context, dir string) (string, error) {
	mods, err := t.goModules(ctx)
	if err != nil {
		return "", err
	}

	daggerModules, err := daggertoml.ModuleDirs(ctx, t.source)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Go module |\n| :--- |\n")

	for _, m := range mods {
		if slices.Contains(daggerModules, m.Path) ||
			slices.Contains(strings.Split(m.Path, "/"), "testdata") {
			continue
		}

		reach, err := t.reachesDagger(ctx, m)
		if err != nil {
			return "", err
		}

		if slices.Contains(slices.Collect(maps.Values(reach)), true) {
			continue
		}

		rel, err := filepath.Rel(dir, m.Path)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "| [`%s`](%s) |\n", m.Path, filepath.ToSlash(rel))
	}

	return b.String(), nil
}
