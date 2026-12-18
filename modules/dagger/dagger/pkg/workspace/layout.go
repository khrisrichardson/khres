// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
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
		{declaration.GoMods, &l.Modules}, {declaration.GoSources, &l.Packages},
	} {
		files, err := source.Glob(ctx, d.pattern)
		if err != nil {
			return GoLayout{}, err
		}

		for _, f := range files {
			if d.pattern == declaration.GoMods && vendored(f) {
				continue
			}

			*d.dirs = append(*d.dirs, path.Dir(f))
		}

		slices.Sort(*d.dirs)
		*d.dirs = slices.Compact(*d.dirs)
	}

	var err error
	if l.DaggerModules, err = daggerModuleDirsIn(ctx, source); err != nil {
		return GoLayout{}, err
	}

	return l, nil
}

// GoPackagesBelow returns the patterns of what loading the Go packages of the
// module at each of dirs reads, as layout lays them out: the Go files, go.mod
// and go.sum below each, with the patterns of embedded that lie below one. A
// Dagger module below a module is a Go module of its own, which nothing built
// from the module above reads, so a module that holds one reads none of its
// files: it reads the go.mod and go.sum of each other module from it down,
// its own among them, and the Go files of each other package, by directory.
func GoPackagesBelow(dirs, embedded []string, layout GoLayout) []string {
	var out []string

	for _, dir := range dirs {
		nested := slices.DeleteFunc(slices.Clone(layout.DaggerModules), func(m string) bool {
			return m == dir || !under(m, dir)
		})

		inside := func(p string) bool {
			below := func(n string) bool { return under(p, n) }

			return under(p, dir) && !slices.ContainsFunc(nested, below)
		}
		if len(nested) == 0 {
			for _, p := range []string{declaration.GoSources, declaration.GoMods, declaration.GoSums} {
				out = append(out, Below(dir, p))
			}
		} else {
			for _, mod := range layout.Modules {
				if inside(mod) {
					out = append(out, Below(mod, "go.mod"), Below(mod, "go.sum"))
				}
			}

			for _, pkg := range layout.Packages {
				if inside(pkg) {
					out = append(out, Below(pkg, "*.go"))
				}
			}
		}

		for _, e := range embedded {
			if inside(e) {
				out = append(out, e)
			}
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// under reports whether p, a path or pattern from the workspace's root, lies
// below dir, or is dir.
func under(p, dir string) bool {
	return dir == "." || p == dir || strings.HasPrefix(p, dir+"/")
}

// Below returns pattern, a pattern from the workspace's root, rooted at dir.
func Below(dir, pattern string) string {
	if dir == "." {
		return pattern
	}

	return path.Join(dir, pattern)
}
