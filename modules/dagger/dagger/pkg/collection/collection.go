// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package collection finds the items of a collection a workspace.Files declares
// a check for each item of, such as the Go modules of the workspace or their
// tests, and resolves the sources of the root and of each item.
//
// It rests on workspace, discovery, discovery/directory and tree/directory.
package collection

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// A Discovery finds the items of a collection whose every item is a
// check of its own, such as a lint for each Go module, and what each reads,
// so a change reaches the items it reaches, not the whole collection. A
// Files names one as its Collection, and its Inputs are then what every item
// reads besides its own.
type Discovery struct {
	// Kind is the name a Files' Collection gives it.
	Kind string
	// From are the patterns of the files Find reads.
	From []string
	// Within are the patterns of every file an item may read, as Resolved
	// takes them: what each item reads lies within them.
	Within []string
	// Find returns each item of dir, by its key, with the patterns of the
	// files it reads; dir holds at least the files From names.
	Find func(ctx context.Context, dir *core.Directory) (map[string][]string, error)
}

// Discoveries are the collections a Files may declare a check for each
// item of.
var Discoveries = []Discovery{
	{
		Kind:   workspace.GoModulePackages,
		From:   []string{workspace.GoMods, workspace.GoSources, workspace.Config},
		Within: workspace.GoPackages,
		Find:   goModuleItems,
	},
	{
		Kind:   workspace.GoModuleTests,
		From:   []string{workspace.GoMods, workspace.GoSources, workspace.Config},
		Within: slices.Concat(workspace.GoPackages, []string{workspace.GoModuleFiles}),
		Find:   goModuleTests,
	},
	{
		Kind:   workspace.ShellScriptFiles,
		From:   []string{workspace.ShellScripts, workspace.Attributes},
		Within: []string{workspace.ShellScripts, workspace.Attributes},
		Find:   shellScriptItems,
	},
}

// Find returns the items of the collection kind names in dir, as its
// Discovery finds them.
func Find(
	ctx context.Context, dir *core.Directory, kind string,
) (map[string][]string, error) {
	d, err := byKind(kind)
	if err != nil {
		return nil, err
	}

	return d.Find(ctx, dir)
}

// byKind returns the Discovery kind names.
func byKind(kind string) (Discovery, error) {
	for _, d := range Discoveries {
		if d.Kind == kind {
			return d, nil
		}
	}

	return Discovery{}, fmt.Errorf("no collection is named %q", kind)
}

// goModuleItems returns the Go modules of dir, each with the Go files,
// go.mod, go.sum and embedded files of its own directory and of the
// directories its replaces reach.
func goModuleItems(ctx context.Context, dir *core.Directory) (map[string][]string, error) {
	mods, err := workspace.GoModules(ctx, dir)
	if err != nil {
		return nil, err
	}

	source := treedirectory.Tree{Directory: dir}

	embedded, err := discovery.Embedded(ctx, source)
	if err != nil {
		return nil, err
	}

	layout, err := workspace.GoLayoutOf(ctx, source)
	if err != nil {
		return nil, err
	}

	replaces := make(map[string][]string, len(mods))
	for _, m := range mods {
		file := path.Join(m.Path, "go.mod")

		contents, err := dir.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		if replaces[m.Path], err = workspace.LocalReplaces(file, contents); err != nil {
			return nil, err
		}
	}

	out := make(map[string][]string, len(mods))
	for _, m := range mods {
		out[m.Path] = workspace.GoPackagesBelow(reached(m.Path, replaces), embedded, layout)
	}

	return out, nil
}

// goModuleTests returns the Go modules of dir as goModuleItems does, each
// also with every file below its own directory.
func goModuleTests(ctx context.Context, dir *core.Directory) (map[string][]string, error) {
	out, err := goModuleItems(ctx, dir)
	if err != nil {
		return nil, err
	}

	for key, patterns := range out {
		patterns = append(patterns, workspace.Below(key, "**"))
		slices.Sort(patterns)
		out[key] = slices.Compact(patterns)
	}

	return out, nil
}

// shellScriptItems returns the hand-written shell scripts of dir, each keyed by
// its path and reading only itself: the files discovery.ShellScripts finds
// that .gitattributes does not mark generated.
func shellScriptItems(ctx context.Context, dir *core.Directory) (map[string][]string, error) {
	authored, err := workspace.WithoutGenerated(ctx, dir)
	if err != nil {
		return nil, err
	}

	patterns, err := discovery.ShellScripts(ctx, treedirectory.Tree{Directory: authored})
	if err != nil {
		return nil, err
	}

	out := map[string][]string{}

	for _, p := range patterns {
		files, err := authored.Glob(ctx, p)
		if err != nil {
			return nil, fmt.Errorf("find %s: %w", p, err)
		}

		for _, f := range files {
			out[f] = []string{f}
		}
	}

	return out, nil
}

// reached returns from and every directory the replaces of the modules it
// reaches name, sorted.
func reached(from string, replaces map[string][]string) []string {
	seen := map[string]bool{from: true}

	queue := []string{from}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]

		for _, r := range replaces[dir] {
			if !seen[r] {
				seen[r] = true
				queue = append(queue, r)
			}
		}
	}

	dirs := make([]string, 0, len(seen))
	for dir := range seen {
		dirs = append(dirs, dir)
	}

	slices.Sort(dirs)

	return dirs
}

// Root returns the keys of the items of the collection f declares a
// check for each item of, found in ws, sorted, and the directory of every
// file an item may read, with f's Inputs: what Source reads an item's
// files from. A collection holds the root, not each item's files beside its
// keys, since narrowing a collection to some items narrows only its keys.
func Root(
	ctx context.Context, ws *core.Workspace, f workspace.Files,
) ([]string, *core.Directory, error) {
	d, err := byKind(f.Collection)
	if err != nil {
		return nil, nil, err
	}

	root, err := directory.Resolved(
		ctx, ws, workspace.Files{Inputs: slices.Concat(f.Inputs, d.Within)},
	)
	if err != nil {
		return nil, nil, err
	}

	found, err := d.Find(ctx, root)
	if err != nil {
		return nil, nil, err
	}

	return slices.Sorted(maps.Keys(found)), root, nil
}

// Source returns the files the item key of the collection f declares
// a check for each item of reads, from root, as Root returns it: f's
// Inputs and the item's own.
func Source(
	ctx context.Context, root *core.Directory, f workspace.Files, key string,
) (*core.Directory, error) {
	found, err := Find(ctx, root, f.Collection)
	if err != nil {
		return nil, err
	}

	patterns, ok := found[key]
	if !ok {
		return nil, fmt.Errorf("no item of %s is keyed %s", f.Collection, key)
	}

	return root.Filter(core.DirectoryFilterOpts{Include: slices.Concat(f.Inputs, patterns)}), nil
}
