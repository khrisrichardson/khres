// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	npmlock "github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"

	"dagger/vuln-validate/internal/dagger"
)

// npmFiles is what Npm reads: any OpenVEX documents, which accept
// vulnerabilities, the npm tools' locks, and osv.dev, which changes with no
// change here.
var npmFiles = declaration.Files{
	Inputs:  slices.Concat([]string{vex.OptionalDocuments}, npmlock.Files),
	Network: true,
}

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
	locks, err := src.Glob(ctx, "**/"+npmlock.File)
	if err != nil {
		return nil, nil, err
	}

	locks = npmlock.Own(locks)
	if len(locks) == 0 {
		return nil, nil, errors.New("no npm tool is locked; the search must be wrong")
	}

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

// npmPackages returns the packages contents, a package-lock.json, locks from a registry, as
// osv.dev names them.
func npmPackages(contents []byte) ([]osv.Package, error) {
	packages, err := npmlock.Packages(contents)
	if err != nil {
		return nil, fmt.Errorf("the lock: %w", err)
	}

	out := make([]osv.Package, len(packages))
	for i, p := range packages {
		out[i] = osv.Package{Ecosystem: osv.Npm, Name: p.Name, Version: p.Version}
	}

	return out, nil
}
