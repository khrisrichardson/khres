// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package module holds Go's concepts of a Dagger workspace: its Go files,
// go.mod and go.sum files, by GoSources, GoMods, GoSums and GoModFiles; its Go
// modules, each go.mod outside a vendor directory as go work use -r finds them,
// with GoModules and GoModulesIn, and Each and EachChange to run a step in each
// at once; and GoLayout, where its Go code lies.
//
// It states the workspace's Go modules as collections, each module an item a
// check runs for on its own, and registers them with the engine's discovery:
// Packages, each module as loading its packages reads it, and Tests, each with
// a test, as its tests read it. It registers too the stand-ins for the files
// Go's own rules name, Embeds, the files the Go packages embed, Compiled, what
// they are built from beside their Go files, and Files, every file of the Go
// modules, and states PackageFiles, what loading the workspace's Go packages
// reads. It holds too the parts of a go.mod and go.sum a generator may own,
// GoRequires, GoReplaces, Tidy and WorkspaceReplaces, the replaces of the
// repository's own modules by their directories, and registers their
// constructors with the declaration package, so a declaration may name them;
// and GoSDK, what the generator of Dagger's Go SDK declares, which it registers
// with the declarations package, since the SDK has no source in the workspace
// to declare it.
//
// It rests on the engine's declaration, declarations, discovery, tree and
// dagger/toml packages. Its finders read a tree.Tree; declaration brings in
// the Dagger SDK, and GoModules and EachChange take Dagger's types.
package module

import (
	"cmp"
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Packages are the workspace's Go modules, each keyed by its directory. An
// item reads the Go packages of its module, and those they and their tests import
// of every module its go.mod replaces with a directory of the workspace, to the
// end of that chain, since loading its packages loads those and no other.
const Packages = "go:module-packages"

// Tests are the workspace's Go modules with a test file, each keyed by its
// directory, as their tests read them: what an item of Packages reads, and
// every file of its own module, which a test may open as it runs. A module
// without one has nothing for go test to run, so it is no item.
const Tests = "go:module-tests"

// Files stands, among the patterns a Files reads, for every file of the
// workspace's Go modules, which a test may open as it runs: everything below
// each directory with a go.mod.
const Files = "go:modules"

const (
	// GoSources are the workspace's Go files.
	GoSources = "**/*.go"
	// goTests are the workspace's Go test files, which are among GoSources.
	goTests = "**/*_test.go"
	// GoMods are the workspace's go.mod files.
	GoMods = "**/go.mod"
	// GoSums are the workspace's go.sum files.
	GoSums = "**/go.sum"
)

// GoModFiles are each Go module's go.mod and go.sum.
var GoModFiles = []string{GoMods, GoSums}

// PackageFiles are what loading the workspace's Go packages reads: their Go
// files and modules, what else they are built from, and the files they embed.
var PackageFiles = []string{GoSources, GoMods, GoSums, Compiled, Embeds}

// from are the patterns of the files finding either collection's items reads.
var from = []string{GoMods, GoSources, declaration.Config}

// holds are the patterns of the files an item of either collection may read:
// what loading packages reads, and what finding the items reads, dagger.toml
// among it, since each check finds its item again in these files alone.
var holds = slices.Concat(PackageFiles, CompiledSources, from)

//nolint:gochecknoinits // an owner registers its discoveries in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Embeds,
		From:     []string{GoSources},
		Find:     Embedded,
		Optional: true,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: Compiled,
		From:     []string{GoSources},
		Within:   CompiledSources,
		Find:     compiledPatterns,
		Optional: true,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     []string{GoMods},
		Find:     files,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: Packages,
		From:     from,
		Within:   holds,
		Items:    PackagesIn,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: Tests,
		From:     from,
		Within:   slices.Concat(holds, []string{Files}),
		Items:    tests,
	})
}

// files returns the patterns of every file of the Go modules of source:
// everything below each directory with a go.mod.
func files(ctx context.Context, source tree.Tree) ([]string, error) {
	mods, err := source.Matching(ctx, []string{GoMods})
	if err != nil {
		return nil, err
	}

	out := make([]string, 0, len(mods))
	for _, m := range mods {
		out = append(out, path.Join(tree.Exactly(path.Dir(m)), "**"))
	}

	slices.Sort(out)

	return out, nil
}

// PackagesIn returns the Go modules of source, by directory, each with the
// patterns of what loading its packages reads: the Go files, go.mod, go.sum and
// embedded files of its own directory, the go.mod and go.sum of each directory its
// replaces reach, the Go files and embedded files of the packages there that its own
// import, and what else those packages are built from.
func PackagesIn(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	mods, err := GoModulesIn(ctx, source)
	if err != nil {
		return nil, err
	}

	beside, err := Beside(ctx, source)
	if err != nil {
		return nil, err
	}

	layout, err := GoLayoutOf(ctx, source)
	if err != nil {
		return nil, err
	}

	replaces, replaced := make(map[string][]replacement, len(mods)), map[string]bool{}
	for _, m := range mods {
		file := path.Join(m.Path, "go.mod")

		contents, readErr := source.Contents(ctx, file)
		if readErr != nil {
			return nil, readErr
		}

		if replaces[m.Path], err = localReplacements(file, contents); err != nil {
			return nil, err
		}

		for _, r := range replaces[m.Path] {
			replaced[r.module] = true
		}
	}

	packages, err := importsIn(ctx, source, layout, slices.Sorted(maps.Keys(replaced)))
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(mods))
	for _, m := range mods {
		of := reached(m.Path, replaces)
		patterns := slices.Concat(GoPackagesBelow([]string{m.Path}, beside, layout),
			goPackages(importedBy(m.Path, of, packages), beside))

		for _, r := range of {
			patterns = append(patterns, path.Join(tree.Exactly(r.dir), "go.mod"),
				path.Join(tree.Exactly(r.dir), "go.sum"))
		}

		slices.Sort(patterns)
		out[m.Path] = slices.Compact(patterns)
	}

	return out, nil
}

// tests returns the Go modules of source with a test file, as PackagesIn does,
// each also with every file below its own directory.
func tests(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	out, err := PackagesIn(ctx, source)
	if err != nil {
		return nil, err
	}

	files, err := source.Glob(ctx, goTests)
	if err != nil {
		return nil, err
	}

	tested := map[string]bool{}

	for _, file := range files {
		if dir, ok := Of(file, out); ok {
			tested[dir] = true
		}
	}

	for key, patterns := range out {
		if !tested[key] {
			delete(out, key)

			continue
		}

		patterns = append(patterns, path.Join(tree.Exactly(key), "**"))
		slices.Sort(patterns)
		out[key] = slices.Compact(patterns)
	}

	return out, nil
}

// Of returns the directory of the module of mods, which its directory keys,
// whose ./... has file, a Go file: the nearest one at or above it. It
// returns false when there is none, and when Go ignores the file: one whose
// name, or a directory of whose path below the module, starts with a dot or an
// underscore, and one in a testdata or vendor directory.
func Of[V any](file string, mods map[string]V) (string, bool) {
	ignored := func(name string) bool {
		return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
			name == "testdata" || name == vendorDirectory
	}

	if ignored(path.Base(file)) {
		return "", false
	}

	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if _, ok := mods[dir]; ok {
			return dir, true
		}

		if dir == "." || ignored(path.Base(dir)) {
			return "", false
		}
	}
}

// reached returns each replacement of the module in from and of the modules those reach,
// once, sorted by directory.
func reached(from string, replaces map[string][]replacement) []replacement {
	seen, found := map[string]bool{from: true}, map[replacement]bool{}

	queue := []string{from}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]

		for _, r := range replaces[dir] {
			found[r] = true

			if !seen[r.dir] {
				seen[r.dir] = true
				queue = append(queue, r.dir)
			}
		}
	}

	return slices.SortedFunc(maps.Keys(found), func(a, b replacement) int {
		return cmp.Or(strings.Compare(a.dir, b.dir), strings.Compare(a.module, b.module))
	})
}
