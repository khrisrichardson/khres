// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package members finds the members of a collection a workspace.Files declares
// a check for each member of, such as the Go modules of the workspace or their
// tests, and resolves the sources of the root and of each member.
//
// It rests on workspace and discover.
package members

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/discover"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// A Discovery finds the members of a collection whose every member is a
// check of its own, such as a lint for each Go module, and what each reads,
// so a change reaches the members it reaches, not the whole collection. A
// Files names one by its Members, and its Reads are then what every member
// reads besides its own.
type Discovery struct {
	// Kind is the name a Files' Members gives it.
	Kind string
	// From are the patterns of the files Find reads.
	From []string
	// Within are the patterns of every file a member may read, as Resolved
	// takes them: what each member reads lies within them.
	Within []string
	// Find returns each member of dir, by its key, with the patterns of the
	// files it reads; dir holds at least the files From names.
	Find func(ctx context.Context, dir *core.Directory) (map[string][]string, error)
}

// Discoveries are the collections a Files may declare a check for each
// member of.
var Discoveries = []Discovery{
	{
		Kind:   workspace.GoModulePackages,
		From:   []string{workspace.GoMods, workspace.GoSources},
		Within: workspace.GoPackages,
		Find:   goModuleMembers,
	},
	{
		Kind: workspace.GoModuleTests, From: []string{workspace.GoMods, workspace.GoSources},
		Within: slices.Concat(workspace.GoPackages, []string{workspace.GoModuleFiles}),
		Find:   goModuleTests,
	},
}

// Find returns the members of the collection kind names in dir, as its
// Discovery finds them.
func Find(
	ctx context.Context, dir *core.Directory, kind string,
) (map[string][]string, error) {
	d, err := discovery(kind)
	if err != nil {
		return nil, err
	}
	return d.Find(ctx, dir)
}

// discovery returns the Discovery kind names.
func discovery(kind string) (Discovery, error) {
	for _, d := range Discoveries {
		if d.Kind == kind {
			return d, nil
		}
	}
	return Discovery{}, fmt.Errorf("no collection of members is named %q", kind)
}

// goModuleMembers returns the Go modules of dir, each with the Go files,
// go.mod, go.sum and embedded files of its own directory and of the
// directories its replaces reach.
func goModuleMembers(ctx context.Context, dir *core.Directory) (map[string][]string, error) {
	mods, err := workspace.GoModules(ctx, dir)
	if err != nil {
		return nil, err
	}
	embedded, err := discover.Embedded(ctx, dir)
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
		if replaces[m.Path], err = localReplaces(file, contents); err != nil {
			return nil, err
		}
	}
	out := make(map[string][]string, len(mods))
	for _, m := range mods {
		out[m.Path] = goPackagePatterns(reached(m.Path, replaces), embedded)
	}
	return out, nil
}

// goModuleTests returns the Go modules of dir as goModuleMembers does, each
// also with every file below its own directory.
func goModuleTests(ctx context.Context, dir *core.Directory) (map[string][]string, error) {
	out, err := goModuleMembers(ctx, dir)
	if err != nil {
		return nil, err
	}
	for key, patterns := range out {
		patterns = append(patterns, below(key, "**"))
		slices.Sort(patterns)
		out[key] = slices.Compact(patterns)
	}
	return out, nil
}

// localReplaces returns the directories the replace directives of the go.mod
// at file, holding contents, name, relative to the workspace's root. It parses
// strictly, since a lax parse, as of a dependency's go.mod, leaves replace
// directives out.
func localReplaces(file, contents string) ([]string, error) {
	f, err := modfile.Parse(file, []byte(contents), nil)
	if err != nil {
		return nil, fmt.Errorf("parse the replace directives of %s: %w", file, err)
	}
	var dirs []string
	for _, r := range f.Replace {
		if modfile.IsDirectoryPath(r.New.Path) {
			dirs = append(dirs, path.Join(path.Dir(file), r.New.Path))
		}
	}
	return dirs, nil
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

// goPackagePatterns returns the patterns of what loading the Go packages below
// dirs reads: GoPackages, rooted at each, with the patterns of embedded that
// lie below one.
func goPackagePatterns(dirs, embedded []string) []string {
	var out []string
	for _, dir := range dirs {
		for _, p := range []string{workspace.GoSources, workspace.GoMods, workspace.GoSums} {
			out = append(out, below(dir, p))
		}
		for _, e := range embedded {
			if dir == "." || strings.HasPrefix(e, dir+"/") {
				out = append(out, e)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// below returns pattern, a pattern from the workspace's root, rooted at dir.
func below(dir, pattern string) string {
	if dir == "." {
		return pattern
	}
	return path.Join(dir, pattern)
}

// Root returns the keys of the members of the collection f declares a
// check for each member of, found in ws, sorted, and the directory of every
// file a member may read, with f's Reads: what Source reads a member's
// files from. A collection holds the root, not each member's files beside its
// keys, since narrowing a collection to some members narrows only its keys.
func Root(
	ctx context.Context, ws *core.Workspace, f workspace.Files,
) ([]string, *core.Directory, error) {
	d, err := discovery(f.Members)
	if err != nil {
		return nil, nil, err
	}
	root, err := discover.Resolved(ctx, ws, workspace.Files{Reads: slices.Concat(f.Reads, d.Within)})
	if err != nil {
		return nil, nil, err
	}
	found, err := d.Find(ctx, root)
	if err != nil {
		return nil, nil, err
	}
	return slices.Sorted(maps.Keys(found)), root, nil
}

// Source returns the files the member key of the collection f declares
// a check for each member of reads, from root, as Root returns it: f's
// Reads and the member's own.
func Source(
	ctx context.Context, root *core.Directory, f workspace.Files, key string,
) (*core.Directory, error) {
	found, err := Find(ctx, root, f.Members)
	if err != nil {
		return nil, err
	}
	patterns, ok := found[key]
	if !ok {
		return nil, fmt.Errorf("no member of %s is keyed %s", f.Members, key)
	}
	return root.Filter(core.DirectoryFilterOpts{Include: slices.Concat(f.Reads, patterns)}), nil
}
