// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package lock reads which packages a package-lock.json locks, each at the one version that
// npm installs from it.
//
// It is a Go package, not a Dagger module, so whoever asks a database about those packages
// and whoever judges them by its answer read a lock the same way.
package lock

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// File is the name npm gives a lock.
const File = "package-lock.json"

// Files are the patterns of the locks of a tree. Own leaves out those that no one there wrote.
var Files = []string{"**/" + File}

// installed is the directory npm installs packages in.
const installed = "node_modules/"

// Package is a version of a package that a lock locks.
type Package struct {
	// Name is the package's name, with its scope.
	Name    string
	Version string
}

// elsewhere are the starts of where a lock resolves a package from outside any registry: a
// Git repository, and a file or directory.
var elsewhere = []string{"git", "file:"}

// versions are the lockfile versions that Packages reads: those with a packages section,
// which npm 7 and later write.
var versions = []int{2, 3}

// Own returns those of paths, sorted, that are not in an installed package.
func Own(paths []string) []string {
	return slices.Sorted(func(yield func(string) bool) {
		for _, p := range paths {
			if !strings.Contains("/"+p, "/"+installed) && !yield(p) {
				return
			}
		}
	})
}

// Packages returns the packages contents, a package-lock.json, locks, once each, in order:
// each entry under a node_modules/ but a link, one resolved from outside any registry, and
// an optional one that is not installed, which has no version. It is named by its name
// field, which npm writes when a package's directory is an alias, and by its path after the
// last node_modules/ otherwise. An entry need not say where it is resolved from: a package
// bundled in another does not, and nor does any under npm's omit-lockfile-registry-resolved.
// A lock of a lockfile version with no packages section is an error.
func Packages(contents []byte) ([]Package, error) {
	var file struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Name     string `json:"name"`
			Version  string `json:"version"`
			Resolved string `json:"resolved"`
			Link     bool   `json:"link"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(contents, &file); err != nil {
		return nil, fmt.Errorf("read the lock: %w", err)
	}

	if !slices.Contains(versions, file.LockfileVersion) {
		return nil, fmt.Errorf("the lock is of lockfile version %d, and only %v are known, "+
			"which npm 7 and later write", file.LockfileVersion, versions)
	}

	out := make([]Package, 0, len(file.Packages))

	for key, p := range file.Packages {
		_, dir, ok := strings.CutLast(key, installed)

		outside := slices.ContainsFunc(elsewhere, func(start string) bool {
			return strings.HasPrefix(p.Resolved, start)
		})
		if !ok || p.Link || p.Version == "" || outside {
			continue
		}

		out = append(out, Package{Name: cmp.Or(p.Name, dir), Version: p.Version})
	}

	slices.SortFunc(out, func(a, b Package) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version))
	})

	return slices.Compact(out), nil
}
