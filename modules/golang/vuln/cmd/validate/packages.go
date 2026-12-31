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

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/vuln-validate/internal/dagger"
)

// packagesFiles is what Packages reads: the pins, and two databases, which change
// with no change here.
var packagesFiles = declaration.Files{Inputs: []string{khrespins.MarkedFiles}, Network: true}

// Packages fails when a pinned Wolfi package has a vulnerability a later version fixes.
//
// It asks osv.dev and Wolfi's own security database which versions fix the known
// vulnerabilities of each Wolfi package a YAML or Go file pins, since each lists fixes that
// the other lacks, and compares them with the pin in Wolfi's version order. When one of
// the two can't be read, it could not run. A vulnerability that a later version fixes
// fails until the pin moves, which the weekly upgrade does, or a run of it by hand does
// at once. When Wolfi's index has no such version, the finding says so and which
// database lists it. One that
// no version fixes yet, which Chainguard marks pending an upstream fix, does
// not fail, since no move clears it; Binaries holds the Go binaries among the
// package's files to what they reach.
//
// Its receipt examines each pinned Wolfi package version, as
// pkg:apk/wolfi/<name>@<version>, and finds each with a vulnerability a later
// version fixes.
// +check
// +cache="24h"
func (*VulnValidate) Packages(ctx context.Context, ws *dagger.Workspace) error {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun("vuln-validate packages", version)

	return receipt(ctx, run, versionErr, func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, packagesFiles)
		if err != nil {
			return err
		}

		pins, err := khrespins.Marked(ctx, treedirectory.Tree{Directory: src})
		if err != nil {
			return err
		}

		pkgs := wolfiPackages(pins)
		if len(pkgs) == 0 {
			return errors.New("no Wolfi package is pinned; the search must be wrong")
		}

		pinned := map[string][]string{}
		for _, p := range pkgs {
			pinned[p.name] = append(pinned[p.name], p.version)
		}

		fixes, err := wolfios.FetchFixes(ctx, fetch.RetryClient, pinned)
		if err != nil {
			return err
		}

		found, err := packagesVerdict(pkgs, fixes)
		if err != nil {
			return err
		}

		examined := make([]string, 0, len(pkgs))
		for _, p := range pkgs {
			examined = append(examined, wolfiPURL(p.name, p.version))
		}

		outcome.Reported(run, outcome.KindPackage, examined...)
		judgePinned(run, found)

		return nil
	})
}

// wolfiPackage is a version of a Wolfi package that a file pins.
type wolfiPackage struct{ name, version string }

// wolfiPackages returns every Wolfi package version pins name, once each, in
// order.
func wolfiPackages(pins []marker.Pin) []wolfiPackage {
	seen := map[wolfiPackage]bool{}

	for i := range pins {
		if name, ok := wolfios.Pinned(&pins[i]); ok {
			seen[wolfiPackage{name: name, version: pins[i].Version}] = true
		}
	}

	return slices.SortedFunc(maps.Keys(seen), func(a, b wolfiPackage) int {
		return strings.Compare(a.name+" "+a.version, b.name+" "+b.version)
	})
}

// packagesVerdict returns a result for every one of pkgs with a vulnerability that a
// version above its own fixes, naming the vulnerabilities and the version that fixes them
// all, as fixes gives them, and why no pin can move there when none can. A
// version that does not read is why it could not judge them.
func packagesVerdict(pkgs []wolfiPackage, fixes *wolfios.Fixes) ([]result, error) {
	var (
		out  []result
		errs []error
	)

	for _, p := range pkgs {
		above, err := fixes.Above(p.name, p.version)
		if err != nil {
			errs = append(errs, fmt.Errorf("pinned Wolfi package %s %s: %w", p.name, p.version, err))

			continue
		}

		if len(above.Advisories) == 0 {
			continue
		}

		next := ": move its pin"
		if above.Why != "" {
			next = ", but " + above.Why
		}

		out = append(out, result{wolfiPURL(p.name, p.version), rulePackageFixed, fmt.Sprintf(
			"pinned Wolfi package %s %s is affected by %s, which %s fixes%s",
			p.name, p.version, strings.Join(above.Advisories, ", "), above.Version, next)})
	}

	return out, errors.Join(errs...)
}
