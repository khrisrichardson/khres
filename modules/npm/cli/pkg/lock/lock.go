// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package lock reads which packages the package-lock.json files of a tree lock, each at the
// one version that npm installs from it, and which of them are from npm's own registry.
//
// It is a Go package, not a Dagger module, so whoever asks a database about those packages
// and whoever judges them by its answer read a lock the same way.
package lock

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"
)

// File is the name npm gives a lock.
const File = "package-lock.json"

// Files are the patterns of what In reads but the update policy, policy.File: the locks of a
// tree, and npm's settings beside them, which say where a package is installed from when its
// lock does not.
var Files = []string{"**/" + File, "**/" + settings.File}

// installed is the directory npm installs packages in.
const installed = "node_modules/"

// Package is a version of a package that a lock locks.
type Package struct {
	// Name is the package's name, with its scope.
	Name    string
	Version string
}

// Locked is what one lock locks.
type Locked struct {
	// File is the lock, from the root of its tree.
	File string
	// Packages are those from npm's own registry, or from a mirror of it, once each, in
	// order.
	Packages []Package
	// Elsewhere are those from any other registry or host. A public package may have the
	// name of one, so no public host is to be asked about it.
	Elsewhere []Package
}

// outside are the starts of where a lock resolves a package from outside any registry: a
// Git repository, and a file or directory.
var outside = []string{"git", "file:"}

// versions are the lockfile versions that are read: those with a packages section, which
// npm 7 and later write.
var versions = []int{2, 3}

// In returns what each lock of source locks, in the order of the files, but for a lock in an
// installed package, which is that package's own.
//
// A package is from where its lock resolves it. One that the lock resolves from npm's own
// registry, or from nowhere it says, as under npm's omit-lockfile-registry-resolved, is from
// the registry that the .npmrc beside the lock sets for its scope, or else for every package,
// or from npm's own when it sets none: npm reads its own registry's name in a lock as
// whichever registry is set.
// https://docs.npmjs.com/cli/v11/configuring-npm/package-lock-json#packages and
// https://docs.npmjs.com/cli/v11/using-npm/config#replace-registry-host say so. One bundled in
// another is from where that one is. The mirrors of npm's registry are those of source's
// update policy.
func In(ctx context.Context, source tree.Tree) ([]Locked, error) {
	files, err := source.Matching(ctx, Files)
	if err != nil {
		return nil, fmt.Errorf("find the locks: %w", err)
	}

	stated, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("the mirrors of npm's registry: %w", err)
	}

	var out []Locked

	for _, file := range own(files) {
		set := registries{stated: stated}

		if beside := path.Join(path.Dir(file), settings.File); slices.Contains(files, beside) {
			text, readErr := source.Contents(ctx, beside)
			if readErr != nil {
				return nil, fmt.Errorf("read %s: %w", beside, readErr)
			}

			set.read(text)
		}

		contents, readErr := source.Contents(ctx, file)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", file, readErr)
		}

		locked, readErr := packages([]byte(contents), &set)
		if readErr != nil {
			return nil, fmt.Errorf("%s: %w", file, readErr)
		}

		locked.File = file
		out = append(out, *locked)
	}

	return out, nil
}

// own returns the locks of paths, sorted, that are not in an installed package.
func own(paths []string) []string {
	return slices.Sorted(func(yield func(string) bool) {
		for _, p := range paths {
			if path.Base(p) == File && !strings.Contains("/"+p, "/"+installed) && !yield(p) {
				return
			}
		}
	})
}

// entry is a package as a lock has it.
type entry struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Resolved string `json:"resolved"`
	Link     bool   `json:"link"`
	InBundle bool   `json:"inBundle"`
}

// packages returns the packages contents, a package-lock.json, locks from a registry or a
// host: each entry under a node_modules/ but a link, one resolved from outside any registry,
// and an optional one that is not installed, which has no version. It is named by its name
// field, which npm writes when a package's directory is an alias, and by its path after the
// last node_modules/ otherwise. A lock of a lockfile version with no packages section is an
// error.
func packages(contents []byte, from *registries) (*Locked, error) {
	var file struct {
		LockfileVersion int              `json:"lockfileVersion"`
		Packages        map[string]entry `json:"packages"`
	}
	if err := json.Unmarshal(contents, &file); err != nil {
		return nil, fmt.Errorf("read the lock: %w", err)
	}

	if !slices.Contains(versions, file.LockfileVersion) {
		return nil, fmt.Errorf("the lock is of lockfile version %d, and only %v are known, "+
			"which npm 7 and later write", file.LockfileVersion, versions)
	}

	var out Locked

	for key, p := range file.Packages {
		name, ok := named(key, &p)
		if !ok || p.Link || p.Version == "" || isOutside(&p) {
			continue
		}

		to := &out.Packages
		if !fromNpm(file.Packages, key, from) {
			to = &out.Elsewhere
		}

		*to = append(*to, Package{Name: name, Version: p.Version})
	}

	for _, list := range []*[]Package{&out.Packages, &out.Elsewhere} {
		slices.SortFunc(*list, func(a, b Package) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version))
		})
		*list = slices.Compact(*list)
	}

	return &out, nil
}

// named returns the name of p, the package at key of a lock, and false when key is not that
// of an installed package.
func named(key string, p *entry) (string, bool) {
	_, dir, ok := strings.CutLast(key, installed)

	return cmp.Or(p.Name, dir), ok
}

// isOutside reports whether p is resolved from outside any registry.
func isOutside(p *entry) bool {
	return slices.ContainsFunc(outside, func(start string) bool {
		return strings.HasPrefix(p.Resolved, start)
	})
}

// fromNpm reports whether the package at key of all, the packages of a lock, is from npm's
// own registry. One bundled in another, of which the lock says nothing else, is only when
// that one is too.
func fromNpm(all map[string]entry, key string, from *registries) bool {
	p := all[key]
	name, _ := named(key, &p)

	if !from.npm(name, p.Resolved) {
		return false
	}

	if !p.InBundle || p.Resolved != "" {
		return true
	}

	in, _, _ := strings.CutLast(key, "/"+installed)
	if _, ok := all[in]; !ok || in == key {
		return true
	}

	return fromNpm(all, in, from)
}
