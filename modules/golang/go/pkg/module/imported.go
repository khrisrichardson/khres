// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A replacement is a directory of the workspace that a go.mod replaces a module by.
type replacement struct {
	// module is the path that the go.mod replaces, which the imports of its packages
	// start with.
	module string
	dir    string
}

// A goPackage is a directory of Go files.
type goPackage struct {
	// module is the directory of the Go module that it is in, or "" for none.
	module string
	// build are the imports of the files that go build reads, and tests those of the test
	// files: the ones that may be of the workspace.
	build, tests []string
}

// importsIn returns the packages of source that layout has, by directory, with what they
// import of modules. It takes an import from a line that quotes such a path, so a line that
// only looks like one counts, and so does one whose file a build constraint leaves out: it
// may name more than Go imports, and never less.
func importsIn(
	ctx context.Context, source tree.Tree, layout GoLayout, modules []string,
) (map[string]*goPackage, error) {
	packages, holders := make(map[string]*goPackage, len(layout.Packages)), map[string]bool{}
	for _, m := range layout.Modules {
		holders[m] = true
	}

	for _, p := range layout.Packages {
		packages[p] = &goPackage{module: holding(p, holders)}
	}

	if len(modules) == 0 {
		return packages, nil
	}

	quoted := make([]string, len(modules))
	for i, m := range modules {
		quoted[i] = regexp.QuoteMeta(m)
	}

	pattern := "[\"`](" + strings.Join(quoted, "|") + ")(/[^\"`]*)?[\"`]"

	matches, err := source.Search(ctx, pattern, []string{GoSources})
	if err != nil {
		return nil, fmt.Errorf("find the imports of the workspace's modules: %w", err)
	}

	literal := regexp.MustCompile(pattern)

	for _, m := range matches {
		p := packages[path.Dir(m.File)]
		if p == nil {
			return nil, fmt.Errorf("%s is in no package", m.File)
		}

		of := &p.build
		if strings.HasSuffix(m.File, "_test.go") {
			of = &p.tests
		}

		for _, text := range literal.FindAllString(m.Lines, -1) {
			*of = append(*of, text[1:len(text)-1])
		}
	}

	return packages, nil
}

// holding returns the nearest directory of modules at or above dir, or "" for none.
func holding(dir string, modules map[string]bool) string {
	for ; ; dir = path.Dir(dir) {
		if modules[dir] {
			return dir
		}

		if dir == "." || dir == "/" {
			return ""
		}
	}
}

// importedBy returns the directories, sorted, of those of packages in replaced, what the
// replaces of the module in dir reach, that its own packages import: with their tests, directly
// or through others of replaced, whose own tests don't count. An import that more than one of
// replaced may hold counts for each.
func importedBy(dir string, replaced []replacement, packages map[string]*goPackage) []string {
	seen := map[string]bool{}

	var queue []string

	follow := func(imported []string) {
		for _, importPath := range imported {
			for _, r := range replaced {
				rest, ok := strings.CutPrefix(importPath, r.module)
				if !ok || rest != "" && rest[0] != '/' {
					continue
				}

				if p := path.Join(r.dir, rest); packages[p] != nil && !seen[p] {
					seen[p] = true
					queue = append(queue, p)
				}
			}
		}
	}

	for _, p := range packages {
		if p.module == dir {
			follow(p.build)
			follow(p.tests)
		}
	}

	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]

		follow(packages[p].build)
	}

	return slices.Sorted(maps.Keys(seen))
}

// goPackages returns the patterns of what loading the Go packages in the directories
// packages reads: their Go files, and what of beside, as Beside returns it, lies below them.
func goPackages(packages, beside []string) []string {
	out := make([]string, 0, len(packages))
	for _, p := range packages {
		out = append(out, path.Join(tree.Exactly(p), "*.go"))
	}

	for _, e := range beside {
		if slices.ContainsFunc(packages, func(p string) bool { return within(e, tree.Exactly(p)) }) {
			out = append(out, e)
		}
	}

	return out
}
