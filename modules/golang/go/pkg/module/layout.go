// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"path"
	"path/filepath"
	"slices"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A GoLayout is where a workspace's Go code lies: the directories of its Go
// modules, of those that are Dagger modules, and of its Go packages, each
// sorted.
type GoLayout struct {
	Modules       []string
	DaggerModules []string
	Packages      []string
}

// GoLayoutOf returns where the Go code of source lies, from its go.mod files
// outside a vendor directory, its dagger.toml and its Go files.
func GoLayoutOf(ctx context.Context, source tree.Tree) (GoLayout, error) {
	var l GoLayout
	for _, d := range []struct {
		pattern string
		dirs    *[]string
	}{
		{GoMods, &l.Modules}, {GoSources, &l.Packages},
	} {
		files, err := source.Glob(ctx, d.pattern)
		if err != nil {
			return GoLayout{}, err
		}

		for _, f := range files {
			if d.pattern == GoMods && vendored(f) {
				continue
			}

			*d.dirs = append(*d.dirs, path.Dir(f))
		}

		slices.Sort(*d.dirs)
		*d.dirs = slices.Compact(*d.dirs)
	}

	var err error
	if l.DaggerModules, err = daggertoml.ModuleDirs(ctx, source); err != nil {
		return GoLayout{}, err
	}

	return l, nil
}

// GoPackagesBelow returns the patterns of what loading the Go packages of the
// module at each of dirs reads, as layout lays them out: the Go files, go.mod
// and go.sum below each, with the patterns of beside, as Beside returns them, that
// lie below one. A
// Dagger module below a module is a Go module of its own, which nothing built
// from the module above reads, so a module that holds one reads none of its
// files: it reads the go.mod and go.sum of each other module from it down,
// its own among them, and the Go files of each other package, by directory.
func GoPackagesBelow(dirs, beside []string, layout GoLayout) []string {
	var out []string

	for _, dir := range dirs {
		nested := slices.DeleteFunc(slices.Clone(layout.DaggerModules), func(m string) bool {
			return m == dir || !within(m, dir)
		})

		// inside takes the pattern of a path, as each of beside is.
		inside := func(p string) bool {
			below := func(n string) bool { return within(p, tree.Exactly(n)) }

			return within(p, tree.Exactly(dir)) && !slices.ContainsFunc(nested, below)
		}
		if len(nested) == 0 {
			for _, p := range []string{GoSources, GoMods, GoSums} {
				out = append(out, path.Join(tree.Exactly(dir), p))
			}
		} else {
			for _, mod := range tree.EachExactly(layout.Modules) {
				if inside(mod) {
					out = append(out, path.Join(mod, "go.mod"), path.Join(mod, "go.sum"))
				}
			}

			for _, pkg := range tree.EachExactly(layout.Packages) {
				if inside(pkg) {
					out = append(out, path.Join(pkg, "*.go"))
				}
			}
		}

		for _, e := range beside {
			if inside(e) {
				out = append(out, e)
			}
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// within reports whether file is dir or below it, as paths of the workspace.
func within(file, dir string) bool {
	rel, err := filepath.Rel(dir, file)

	return err == nil && filepath.IsLocal(rel)
}
