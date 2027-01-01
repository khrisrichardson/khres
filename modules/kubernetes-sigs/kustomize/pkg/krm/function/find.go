// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package function

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Framework is the import path of kyaml's function framework, which a
// program builds on to be a KRM function: it reads a ResourceList and writes
// one back.
const Framework = "sigs.k8s.io/kustomize/kyaml/fn/framework"

// definitions are the files among which a config API's
// CustomResourceDefinition lies.
const definitions = "**/*.yaml"

// daggerModule is the file that makes a directory a Dagger module's source.
const daggerModule = "dagger-module.toml"

// Inputs are the patterns of the files Find reads: the Go sources and go.mod
// files, which say which packages are KRM functions, what each imports and
// which Go module holds it, the Dagger modules' configuration, which says
// which main packages are Dagger modules, and the YAML files among which the
// CustomResourceDefinitions of their config APIs lie.
var Inputs = []string{
	gomodule.GoSources, gomodule.GoMods, "**/" + daggerModule, definitions,
}

// BuildExcludes are the patterns of the files a KRM function's build leaves
// out of its source, as Dagger's Exclude option takes them: any .dagger
// directory, which holds a Dagger module's code and never affects a function,
// and any node_modules directory, which holds npm installs, which belong in
// containers. Leaving both out keeps an edit to either from invalidating the
// build.
var BuildExcludes = []string{"**/.dagger", "**/node_modules"}

// A Function is a KRM function: a program that builds on Framework. One that
// imports a package of its own Go module that embeds a
// CustomResourceDefinition serves that config API, the resources it reads its
// configuration from.
type Function struct {
	// Path is the path of the function's Go module, as its go.mod declares
	// it: the function's identity.
	Path string
	// Module is the directory of the function's Go module.
	Module string
	// Main is the directory of the function's main package.
	Main string
	// API is the directory of its config API's CustomResourceDefinition, empty
	// for a function that serves none. The package that embeds it is there or
	// above it.
	API string
	// Group is the group of the CustomResourceDefinition: a resource whose
	// apiVersion is of it configures the function. Empty when API is.
	Group string
}

// Find returns every KRM function of source, by its Go module's path. A KRM
// function is a main package, not a Dagger module's, that imports Framework,
// directly or through packages of source, and it serves the config API, if
// any, of the package of its own Go module it so reaches that embeds a
// CustomResourceDefinition. Neither where a function lies nor what it or its
// API is named takes part, and only an import makes a package an importer, not
// a mention of the path elsewhere. A Dagger module is a main package too, and
// may import a config API to read the resources it describes, but Dagger runs
// it, not kustomize. A Go module holds at most one function.
func Find(ctx context.Context, source tree.Tree) ([]Function, error) {
	modules, err := modulesOf(ctx, source)
	if err != nil {
		return nil, err
	}

	programs, err := importers(ctx, source, modules, Framework)
	if err != nil {
		return nil, err
	}

	mains, err := packageDirs(ctx, source, `^package main\b`)
	if err != nil {
		return nil, err
	}

	apis, err := configAPIs(ctx, source, modules)
	if err != nil {
		return nil, err
	}

	served, err := servedBy(ctx, source, modules, apis)
	if err != nil {
		return nil, err
	}

	byPath := map[string]Function{}

	for _, dir := range slices.Sorted(maps.Keys(programs)) {
		f, ok, err := functionIn(ctx, source, modules, dir, mains[dir], served[dir])
		if err != nil || !ok {
			if err != nil {
				return nil, err
			}

			continue
		}

		if other, ok := byPath[f.Path]; ok {
			return nil, fmt.Errorf("module %s holds more than one KRM function: %s and %s",
				f.Path, other.Main, f.Main)
		}

		byPath[f.Path] = f
	}

	found := slices.Collect(maps.Values(byPath))
	slices.SortFunc(found, func(a, b Function) int { return cmp.Compare(a.Path, b.Path) })

	return found, nil
}

// functionIn returns the KRM function whose main package is in dir, given
// whether dir holds a main package and the config APIs its package reaches,
// and whether there is one. dir is known to reach Framework.
func functionIn(
	ctx context.Context, source tree.Tree, modules goModules, dir string, main bool,
	reached []configAPI,
) (Function, bool, error) {
	if !main {
		return Function{}, false, nil
	}

	dagger, err := source.Exists(ctx, path.Join(dir, daggerModule))
	if err != nil || dagger {
		return Function{}, false, err
	}

	mod := modules.of(dir)

	// A function may reach another's config API, as one that caps its versions
	// at a git reference reaches git's; it serves the one of its own Go module.
	own := slices.DeleteFunc(slices.Clone(reached), func(api configAPI) bool {
		return modules.of(api.dir) != mod
	})

	switch {
	case mod.path == "":
		return Function{}, false, nil
	case len(own) > 1:
		return Function{}, false, fmt.Errorf("%s serves more than one config API of its module: %s",
			dir, strings.Join(dirsOf(own), ", "))
	}

	f := Function{Path: mod.path, Module: mod.dir, Main: dir}
	if len(own) == 1 {
		f.API, f.Group = own[0].dir, own[0].group
	}

	return f, true, nil
}

// goModule is a Go module of the source: its directory and its path.
type goModule struct{ dir, path string }

// goModules are the Go modules of a source, deepest first, so the first that
// holds a directory is the one it belongs to.
type goModules []goModule

// of returns the module dir belongs to, or a zero goModule.
func (m goModules) of(dir string) goModule {
	for _, mod := range m {
		if mod.dir == "." || dir == mod.dir || strings.HasPrefix(dir, mod.dir+"/") {
			return mod
		}
	}

	return goModule{}
}

// importPath returns the import path of the package in dir, or "" when no
// module holds it.
func (m goModules) importPath(dir string) string {
	mod := m.of(dir)

	switch {
	case mod.path == "":
		return ""
	case dir == mod.dir:
		return mod.path
	case mod.dir == ".":
		return mod.path + "/" + dir
	}

	return mod.path + "/" + strings.TrimPrefix(dir, mod.dir+"/")
}

// modulesOf returns the Go modules of source.
func modulesOf(ctx context.Context, source tree.Tree) (goModules, error) {
	files, err := source.Glob(ctx, gomodule.GoMods)
	if err != nil {
		return nil, fmt.Errorf("find go.mod files: %w", err)
	}

	mods := make(goModules, 0, len(files))

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		mods = append(mods, goModule{
			dir: path.Dir(file), path: modfile.ModulePath([]byte(contents)),
		})
	}

	slices.SortFunc(mods, func(a, b goModule) int {
		return cmp.Or(
			cmp.Compare(depth(b.dir), depth(a.dir)),
			cmp.Compare(a.dir, b.dir),
		)
	})

	return mods, nil
}

// depth returns how many directories deep dir lies, "." at none.
func depth(dir string) int {
	if dir == "." {
		return 0
	}

	return strings.Count(dir, "/") + 1
}

// importers returns the directories of the packages of source that import the
// package imported, directly or through other packages of source. A test file's imports
// make no package an importer, and neither does a mention of an import path
// outside an import, such as a constant that names it.
func importers(
	ctx context.Context, source tree.Tree, modules goModules, imported string,
) (map[string]bool, error) {
	found := map[string]bool{}
	next := []string{imported}

	for len(next) > 0 {
		quoted := make([]string, len(next))
		for i, p := range next {
			quoted[i] = regexp.QuoteMeta(p)
		}

		dirs, err := packageDirs(ctx, source, importLine(quoted))
		if err != nil {
			return nil, err
		}

		next = nil

		for _, dir := range slices.Sorted(maps.Keys(dirs)) {
			if found[dir] {
				continue
			}

			found[dir] = true

			if p := modules.importPath(dir); p != "" {
				next = append(next, p)
			}
		}
	}

	return found, nil
}

// importLine returns the pattern of a Go import line of any of quoted, import
// paths each quoted as a regular expression: in an import block or a single
// import, named or not, with no more than a comment after it.
func importLine(quoted []string) string {
	return `^\s*(import\s+)?([A-Za-z_.][A-Za-z0-9_]*\s+)?"(` + strings.Join(quoted, "|") +
		`)"\s*(//.*)?$`
}

// packageDirs returns the directories of the Go source files of source, test
// files left out, with a line that pattern matches.
func packageDirs(ctx context.Context, source tree.Tree, pattern string) (map[string]bool, error) {
	files, err := tree.Holding(ctx, source, pattern, []string{gomodule.GoSources})
	if err != nil {
		return nil, fmt.Errorf("search Go sources for %s: %w", pattern, err)
	}

	dirs := map[string]bool{}

	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") {
			dirs[path.Dir(file)] = true
		}
	}

	return dirs, nil
}

// configAPI is an API a CustomResourceDefinition defines: the directory of the
// CustomResourceDefinition, and its group.
type configAPI struct{ dir, group string }

// dirsOf returns the directories of apis.
func dirsOf(apis []configAPI) []string {
	dirs := make([]string, len(apis))
	for i, api := range apis {
		dirs[i] = api.dir
	}

	return dirs
}

// configAPIs returns the config APIs of source, by the import path of a package
// that embeds the CustomResourceDefinition: one in its directory, or in a
// directory above it in the same Go module. The second leaves the package beside
// the CustomResourceDefinition, which holds the types it is written from, free of
// it.
func configAPIs(
	ctx context.Context, source tree.Tree, modules goModules,
) (map[string][]configAPI, error) {
	matches, err := source.Search(ctx, `^kind: CustomResourceDefinition\s*$`,
		[]string{definitions})
	if err != nil {
		return nil, fmt.Errorf("find CustomResourceDefinitions: %w", err)
	}

	apis := map[string][]configAPI{}

	for _, m := range matches {
		embedding, err := embedders(ctx, source, modules, m.File)
		if err != nil {
			return nil, err
		}

		if len(embedding) == 0 {
			continue
		}

		contents, err := source.Contents(ctx, m.File)
		if err != nil {
			return nil, err
		}

		group, err := groupOf(m.File, contents)
		if err != nil {
			return nil, err
		}

		api := configAPI{dir: path.Dir(m.File), group: group}

		for _, p := range embedding {
			if !slices.Contains(apis[p], api) {
				apis[p] = append(apis[p], api)
			}
		}
	}

	return apis, nil
}

// embedders returns the import paths of the packages of source that embed file by
// its path from their directory: file's own directory, or one above it in the same
// Go module, as a go:embed pattern names no file outside its package's directory.
func embedders(
	ctx context.Context, source tree.Tree, modules goModules, file string,
) ([]string, error) {
	var found []string

	mod := modules.of(path.Dir(file))
	if mod.path == "" {
		return nil, nil
	}

	below := path.Base(file)

	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		embedded, err := source.Search(ctx,
			`^//go:embed (.*[\s"\x60])?`+regexp.QuoteMeta(below)+`(["\x60\s].*)?$`,
			[]string{path.Join(tree.Exactly(dir), "*.go")})
		if err != nil {
			return nil, fmt.Errorf("find the embed of %s: %w", file, err)
		}

		if len(embedded) > 0 {
			found = append(found, modules.importPath(dir))
		}

		if dir == mod.dir || dir == "." {
			return found, nil
		}

		below = path.Join(path.Base(dir), below)
	}
}

// groupOf returns the group of the CustomResourceDefinition in contents, the
// file named name.
func groupOf(name, contents string) (string, error) {
	var crd struct {
		Kind string `yaml:"kind"`
		Spec struct {
			Group string `yaml:"group"`
		} `yaml:"spec"`
	}

	dec := yaml.NewDecoder(strings.NewReader(contents))

	for crd.Kind != "CustomResourceDefinition" {
		crd.Kind, crd.Spec.Group = "", ""

		if err := dec.Decode(&crd); err != nil {
			return "", fmt.Errorf("%s: read its CustomResourceDefinition: %w", name, err)
		}
	}

	if crd.Spec.Group == "" {
		return "", fmt.Errorf("%s: the CustomResourceDefinition names no group", name)
	}

	return crd.Spec.Group, nil
}

// servedBy returns, by the directory of each package of source that imports
// one, directly or through packages of source, the config APIs it reaches,
// given apis, the config APIs by the import path of what embeds them.
func servedBy(
	ctx context.Context, source tree.Tree, modules goModules, apis map[string][]configAPI,
) (map[string][]configAPI, error) {
	served := map[string][]configAPI{}

	for _, p := range slices.Sorted(maps.Keys(apis)) {
		dirs, err := importers(ctx, source, modules, p)
		if err != nil {
			return nil, err
		}

		for dir := range dirs {
			for _, api := range apis[p] {
				if !slices.Contains(served[dir], api) {
					served[dir] = append(served[dir], api)
				}
			}
		}
	}

	return served, nil
}
