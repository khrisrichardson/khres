// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	apko "chainguard.dev/apko/pkg/apk/apk"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/fetch"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/vuln-validate/internal/dagger"
)

// packagesFiles is what Packages reads: the pins, and osv.dev, which changes
// with no change here.
var packagesFiles = declaration.Files{Inputs: []string{khrespins.Files}, Network: true}

// Packages fails when a pinned Wolfi package has a vulnerability a later version fixes.
//
// It asks osv.dev, in one query, which vulnerabilities affect each Wolfi
// package version a YAML file pins, as Chainguard's advisories for Wolfi tell
// it, and reads each one's record for the versions that fix it, in Wolfi's
// version order. One that a later version fixes fails until the pin moves,
// which the weekly upgrade does, or a run of it by hand does at once. One that
// no version fixes yet, which Chainguard marks pending an upstream fix, does
// not fail, since no move clears it; Binaries holds the Go binaries among the
// package's files to what they reach.
// +check
// +cache="24h"
func (*VulnValidate) Packages(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, packagesFiles)
	if err != nil {
		return err
	}

	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return err
	}

	pkgs, err := wolfiPackages(pins)
	if err != nil {
		return err
	}

	if len(pkgs) == 0 {
		return errors.New("no Wolfi package is pinned; the search must be wrong")
	}

	fixed, err := osv.FixedAt(ctx, fetch.RetryClient, pkgs)
	if err != nil {
		return err
	}

	return packagesVerdict(fixed)
}

// wolfiPackages returns every Wolfi package version pins name, once each, in
// order, as osv.dev packages.
func wolfiPackages(pins []khrespins.Pin) ([]osv.Package, error) {
	seen := map[osv.Package]bool{}

	for i := range pins {
		p := &pins[i]
		if !wolfios.IsSetter(p.Setter) {
			continue
		}

		name, err := wolfios.Package(p.Setter)
		if err != nil {
			return nil, err
		}

		seen[osv.Package{Ecosystem: osv.Wolfi, Name: name, Version: p.Pinned()}] = true
	}

	return slices.SortedFunc(maps.Keys(seen), func(a, b osv.Package) int {
		return strings.Compare(a.Name+" "+a.Version, b.Name+" "+b.Version)
	}), nil
}

// packagesVerdict fails on every package with a vulnerability a version above
// its own fixes, naming the vulnerabilities and the smallest version that fixes
// them all, as fixed, FixedAt's answer, gives them.
func packagesVerdict(fixed map[osv.Package]map[string][]string) error {
	pkgs := slices.SortedFunc(maps.Keys(fixed), func(a, b osv.Package) int {
		return strings.Compare(a.Name+" "+a.Version, b.Name+" "+b.Version)
	})

	var errs []error

	for _, p := range pkgs {
		pinned, err := apko.ParseVersion(p.Version)
		if err != nil {
			errs = append(errs, fmt.Errorf("pinned Wolfi package %s %s: %w", p.Name, p.Version, err))

			continue
		}

		var (
			ids     []string
			fix     apko.Version
			fixText string
		)

		for _, id := range slices.Sorted(maps.Keys(fixed[p])) {
			at, text, ok, err := smallestAbove(pinned, fixed[p][id])
			if err != nil {
				errs = append(errs,
					fmt.Errorf("pinned Wolfi package %s %s, %s: %w", p.Name, p.Version, id, err))

				continue
			}

			if !ok {
				continue
			}

			ids = append(ids, id)

			if fixText == "" || apko.CompareVersions(at, fix) > 0 {
				fix, fixText = at, text
			}
		}

		if len(ids) > 0 {
			noun := "vulnerabilities"
			if len(ids) == 1 {
				noun = "vulnerability"
			}

			errs = append(errs, fmt.Errorf(
				"pinned Wolfi package %s %s has %d known %s that %s fixes (%s): move its pin",
				p.Name, p.Version, len(ids), noun, fixText, strings.Join(ids, ", ")))
		}
	}

	return errors.Join(errs...)
}

// smallestAbove returns the smallest of versions above pinned, in Wolfi's
// version order, and false when none is.
func smallestAbove(
	pinned apko.Version, versions []string,
) (least apko.Version, text string, ok bool, err error) {
	for _, s := range versions {
		v, parseErr := apko.ParseVersion(s)
		if parseErr != nil {
			return apko.Version{}, "", false, parseErr
		}

		if apko.CompareVersions(v, pinned) <= 0 {
			continue
		}

		if text == "" || apko.CompareVersions(v, least) < 0 {
			least, text = v, s
		}
	}

	return least, text, text != "", nil
}
