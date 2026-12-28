// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/vuln-validate/internal/dagger"
)

// npmLock is the lock an npm tool's module writes beside its pinned.go.
const npmLock = "package-lock.json"

// npmFiles is what Npm reads: any OpenVEX documents, which accept
// vulnerabilities, the npm tools' locks, and osv.dev, which changes with no
// change here.
var npmFiles = declaration.Files{
	Inputs:  []string{vex.OptionalDocuments, "**/" + npmLock},
	Network: true,
}

// npmElsewhere are the starts of where a lock resolves a package from outside
// any registry: a Git repository, and a file or directory.
var npmElsewhere = []string{"git", "file:"}

// Npm fails when an npm tool locks a package version that a later version fixes.
//
// A known vulnerability in such a package fails unless an OpenVEX statement of
// the workspace accepts it for that tool: that a package the tool's
// package-lock.json installs at its root, as pkg:npm/<name>, is not_affected,
// with why.
//
// An npm tool installs exactly what its package-lock.json locks, so Npm asks
// osv.dev, in one query, which vulnerabilities affect each version locked from
// a registry, a mirror's and a bundled package's too, by the package's own
// name. One no version fixes yet does not fail. One a later version fixes
// clears when the tool's module's overrides generator, which the weekly upgrade
// runs, overrides the version with its fix, and its lock follows. A nightly run
// that fails here starts that upgrade early. An accepted vulnerability fails
// once the tool's lock no longer has it, so the statements never outlive their
// findings.
//
// Its receipt examines each package-lock.json, and finds each package with
// vulnerabilities no statement accepts, and each statement that accepts what
// no lock has or gives no reason.
// +check
// +cache="24h"
func (*VulnValidate) Npm(ctx context.Context, ws *dagger.Workspace) error {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun("vuln-validate npm", version)

	return receipt(ctx, run, versionErr, func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, npmFiles)
		if err != nil {
			return err
		}

		acc, err := readAccepted(ctx, src)
		if err != nil {
			return err
		}

		locks, found, err := npmFindings(ctx, src)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, locks...)
		judgePinned(run, lockVerdict(npmKind, found, acc,
			"run the tool's overrides generator, as the weekly upgrade does, so its lock takes the fix"))

		return nil
	})
}

// npmFindings returns each npm tool's lock in src, and the vulnerabilities a
// later version fixes in what each locks, by each package its lock installs at
// its root.
func npmFindings(ctx context.Context, src *dagger.Directory) ([]string, []lockFinding, error) {
	locks, err := src.Glob(ctx, "**/"+npmLock)
	if err != nil {
		return nil, nil, err
	}

	locks = slices.DeleteFunc(locks, func(p string) bool {
		return strings.Contains("/"+p, "/node_modules/")
	})
	if len(locks) == 0 {
		return nil, nil, errors.New("no npm tool is locked; the search must be wrong")
	}

	slices.Sort(locks)
	owners := make([]string, 0, len(locks))
	read := make([]string, 0, len(locks))
	locked := map[string][]osv.Package{}

	var all []osv.Package

	for _, lock := range locks {
		contents, readErr := src.File(lock).Contents(ctx)
		if readErr != nil {
			return nil, nil, readErr
		}

		packages, parseErr := npmPackages([]byte(contents))
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", lock, parseErr)
		}

		roots, rootErr := npmRoots([]byte(contents))
		if rootErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", lock, rootErr)
		}

		// Every package the lock locks is attributed to each root package,
		// not to the roots whose dependencies reach it, so a lock of several
		// roots names each in a finding. That is exact enough while no
		// statement accepts an npm vulnerability; one that does should be
		// attributed by the dependency closure of each root.
		for _, owner := range roots {
			owners = append(owners, owner)
			locked[owner] = append(locked[owner], packages...)
		}

		read = append(read, lock)
		all = append(all, packages...)
	}

	slices.Sort(owners)
	owners = slices.Compact(owners)

	fixed, err := osv.FixedAt(ctx, fetch.RetryClient, all)
	if err != nil {
		return nil, nil, err
	}

	return read, lockFindings(npmKind, owners, locked, fixed), nil
}

// npmRoots returns the packages lock, a package-lock.json, installs at its
// root, the tool and what it names beside it, sorted.
func npmRoots(lock []byte) ([]string, error) {
	var file struct {
		Packages map[string]struct {
			Dependencies map[string]string `json:"dependencies"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lock, &file); err != nil {
		return nil, fmt.Errorf("read the lock: %w", err)
	}

	roots := slices.Sorted(maps.Keys(file.Packages[""].Dependencies))
	if len(roots) == 0 {
		return nil, errors.New("installs no package at its root")
	}

	return roots, nil
}

// npmLockVersions are the lockfile versions of a package-lock.json that
// npmPackages reads: those with a packages section, which npm 7 and later write.
var npmLockVersions = []int{2, 3}

// npmPackages returns the packages lock, a package-lock.json of a version in
// npmLockVersions, locks, once each, in order: each entry under a node_modules/
// but a link, one resolved from npmElsewhere, and an optional one that is not
// installed, which has no version. It is named by its name field, which npm
// writes when a package's directory is an alias, and by its path after the last
// node_modules/ otherwise. An entry need not say where it is resolved from: a
// package bundled in another does not, and nor does any under npm's
// omit-lockfile-registry-resolved.
func npmPackages(lock []byte) ([]osv.Package, error) {
	var file struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Name     string `json:"name"`
			Version  string `json:"version"`
			Resolved string `json:"resolved"`
			Link     bool   `json:"link"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lock, &file); err != nil {
		return nil, fmt.Errorf("read the lock: %w", err)
	}

	if !slices.Contains(npmLockVersions, file.LockfileVersion) {
		return nil, fmt.Errorf("the lock is of lockfile version %d, and only %v are known, "+
			"which npm 7 and later write", file.LockfileVersion, npmLockVersions)
	}

	seen := map[osv.Package]bool{}

	for key, p := range file.Packages {
		_, dir, ok := strings.CutLast(key, "node_modules/")

		elsewhere := slices.ContainsFunc(npmElsewhere, func(start string) bool {
			return strings.HasPrefix(p.Resolved, start)
		})
		if !ok || p.Link || p.Version == "" || elsewhere {
			continue
		}

		seen[osv.Package{Ecosystem: osv.Npm, Name: cmp.Or(p.Name, dir), Version: p.Version}] = true
	}

	out := make([]osv.Package, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}

	slices.SortFunc(out, func(a, b osv.Package) int {
		return strings.Compare(a.Name+"@"+a.Version, b.Name+"@"+b.Version)
	})

	return out, nil
}
