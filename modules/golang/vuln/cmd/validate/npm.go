// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/fetch"

	"dagger/vuln-validate/internal/dagger"
)

// npmLock is the lock an npm tool's module writes beside its env.yaml.
const npmLock = "package-lock.json"

// npmFiles is what Npm reads: the accepted vulnerabilities, the npm tools'
// locks, and osv.dev, which changes with no change here.
var npmFiles = declaration.Files{
	Inputs:  []string{acceptedFile, "**/" + npmLock},
	Network: true,
}

// npmRegistry is where a lock resolves a package from the npm registry.
const npmRegistry = "https://registry.npmjs.org/"

// Npm fails when an npm tool locks a package version that a later version fixes.
//
// A known vulnerability in such a package fails unless accepted.yaml accepts it
// for that tool, by the directory of its package-lock.json.
//
// An npm tool installs exactly what its package-lock.json locks, so Npm asks
// osv.dev, in one query, which vulnerabilities affect each version locked from
// the npm registry. One no version fixes yet does not fail. One a later version
// fixes clears when the tool's module's overrides generator, which the weekly
// upgrade runs, overrides the version with its fix, and its lock follows. A
// nightly run that fails here starts that upgrade early. An accepted list fails
// once it names an ID the tool's lock no longer has, so it never outlives its
// findings.
// +check
// +cache="24h"
func (*VulnValidate) Npm(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, npmFiles)
	if err != nil {
		return err
	}

	acc, err := readAccepted(ctx, src)
	if err != nil {
		return err
	}

	found, err := npmFindings(ctx, src)
	if err != nil {
		return err
	}

	return lockVerdict(npmKind, found, acc,
		"run the tool's overrides generator, as the weekly upgrade does, so its lock takes the fix")
}

// npmFindings returns the vulnerabilities a later version fixes in what each
// npm tool in src locks, by the directory of its lock.
func npmFindings(ctx context.Context, src *dagger.Directory) ([]lockFinding, error) {
	locks, err := src.Glob(ctx, "**/"+npmLock)
	if err != nil {
		return nil, err
	}

	locks = slices.DeleteFunc(locks, func(p string) bool {
		return strings.Contains("/"+p, "/node_modules/")
	})
	if len(locks) == 0 {
		return nil, errors.New("no npm tool is locked; the search must be wrong")
	}

	slices.Sort(locks)
	owners := make([]string, 0, len(locks))
	locked := map[string][]osv.Package{}

	var all []osv.Package

	for _, lock := range locks {
		contents, readErr := src.File(lock).Contents(ctx)
		if readErr != nil {
			return nil, readErr
		}

		packages, parseErr := npmPackages([]byte(contents))
		if parseErr != nil {
			return nil, fmt.Errorf("%s: %w", lock, parseErr)
		}

		owner := path.Dir(lock)
		owners = append(owners, owner)
		locked[owner] = packages
		all = append(all, packages...)
	}

	fixed, err := osv.FixedAt(ctx, fetch.RetryClient, all)
	if err != nil {
		return nil, err
	}

	return lockFindings(npmKind, owners, locked, fixed), nil
}

// npmPackages returns the packages lock, a package-lock.json of lockfile
// version 2 or 3, locks from the npm registry, once each, in order: each entry
// under packages but the root, a link, or one resolved elsewhere, named by its
// path after the last node_modules/.
func npmPackages(lock []byte) ([]osv.Package, error) {
	var file struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Version  string `json:"version"`
			Resolved string `json:"resolved"`
			Link     bool   `json:"link"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lock, &file); err != nil {
		return nil, err
	}

	if file.LockfileVersion < 2 {
		return nil, fmt.Errorf("lockfile version %d has no packages section; lock it with npm 7 or later",
			file.LockfileVersion)
	}

	seen := map[osv.Package]bool{}

	for key, p := range file.Packages {
		_, after, ok := strings.CutLast(key, "node_modules/")
		if !ok || p.Link || !strings.HasPrefix(p.Resolved, npmRegistry) || p.Version == "" {
			continue
		}

		name := after
		seen[osv.Package{Ecosystem: osv.Npm, Name: name, Version: p.Version}] = true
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
