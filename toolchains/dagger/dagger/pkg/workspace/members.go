// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"golang.org/x/mod/modfile"
)

// A MemberDiscovery finds the members of a collection whose every member is a
// check of its own, such as a lint for each Go module, and what each reads,
// so a change reaches the members it reaches, not the whole collection. A
// Files names one by its Members, and its Reads are then what every member
// reads besides its own.
type MemberDiscovery struct {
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

// GoModulePackages are the workspace's Go modules, each keyed by its directory.
// A member reads the Go packages of its module and of every module its go.mod
// replaces with a directory of the workspace, to the end of that chain, since
// loading its packages loads theirs.
const GoModulePackages = "go:module-packages"

// GoModuleTests are the workspace's Go modules, each keyed by its directory,
// as their tests read them: what a member of GoModulePackages reads, and every
// file of its own module, which a test may open as it runs.
const GoModuleTests = "go:module-tests"

// MemberDiscoveries are the collections a Files may declare a check for each
// member of.
var MemberDiscoveries = []MemberDiscovery{
	{
		Kind: GoModulePackages, From: []string{GoMods, GoSources}, Within: GoPackages,
		Find: goModuleMembers,
	},
	{
		Kind: GoModuleTests, From: []string{GoMods, GoSources},
		Within: slices.Concat(GoPackages, []string{GoModuleFiles}),
		Find:   goModuleTests,
	},
}

// FindMembers returns the members of the collection kind names in dir, as
// its MemberDiscovery finds them.
func FindMembers(
	ctx context.Context, dir *core.Directory, kind string,
) (map[string][]string, error) {
	d, err := memberDiscovery(kind)
	if err != nil {
		return nil, err
	}
	return d.Find(ctx, dir)
}

// memberDiscovery returns the MemberDiscovery kind names.
func memberDiscovery(kind string) (MemberDiscovery, error) {
	for _, d := range MemberDiscoveries {
		if d.Kind == kind {
			return d, nil
		}
	}
	return MemberDiscovery{}, fmt.Errorf("no collection of members is named %q", kind)
}

// goModuleMembers returns the Go modules of dir, each with the Go files,
// go.mod, go.sum and embedded files of its own directory and of the
// directories its replaces reach.
func goModuleMembers(ctx context.Context, dir *core.Directory) (map[string][]string, error) {
	mods, err := GoModules(ctx, dir)
	if err != nil {
		return nil, err
	}
	embedded, err := Embedded(ctx, dir)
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
		for _, p := range []string{GoSources, GoMods, GoSums} {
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

// MemberRoot returns the keys of the members of the collection f declares a
// check for each member of, found in ws, sorted, and the directory of every
// file a member may read, with f's Reads: what MemberSource reads a member's
// files from. A collection holds the root, not each member's files beside its
// keys, since narrowing a collection to some members narrows only its keys.
func (f Files) MemberRoot(
	ctx context.Context, ws *core.Workspace,
) ([]string, *core.Directory, error) {
	d, err := memberDiscovery(f.Members)
	if err != nil {
		return nil, nil, err
	}
	root, err := Files{Reads: slices.Concat(f.Reads, d.Within)}.Resolved(ctx, ws)
	if err != nil {
		return nil, nil, err
	}
	found, err := d.Find(ctx, root)
	if err != nil {
		return nil, nil, err
	}
	return slices.Sorted(maps.Keys(found)), root, nil
}

// MemberSource returns the files the member key of the collection f declares
// a check for each member of reads, from root, as MemberRoot returns it: f's
// Reads and the member's own.
func (f Files) MemberSource(
	ctx context.Context, root *core.Directory, key string,
) (*core.Directory, error) {
	found, err := FindMembers(ctx, root, f.Members)
	if err != nil {
		return nil, err
	}
	patterns, ok := found[key]
	if !ok {
		return nil, fmt.Errorf("no member of %s is keyed %s", f.Members, key)
	}
	return root.Filter(core.DirectoryFilterOpts{Include: slices.Concat(f.Reads, patterns)}), nil
}
