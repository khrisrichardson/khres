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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	wolfi "github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/vulnerability"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/vuln-validate/internal/dagger"
)

// packagesFiles is what Packages reads: the pins, and the workspace's advisories, or, with
// none, two databases, one of them where the update policy says, which change with no change
// here.
var packagesFiles = declaration.Files{
	Inputs:  []string{khrespins.MarkedFiles, advisories.Recording, policy.File},
	Network: true,
}

// Packages fails when a pinned Wolfi package has a vulnerability a later version fixes.
//
// The workspace's advisories.json says which versions fix the known vulnerabilities of
// each Wolfi package a YAML or Go file pins, and it reads no network. A package that the
// file was not asked about ends it as could not run. Without the file it asks osv.dev
// and Wolfi's own security database, or the copy of it in the repository that registryUrls
// of update-policy.yaml names in place of Wolfi's, since each lists fixes that the other lacks, and
// when one of the two can't be read, it could not run. It compares the fixes with the
// pin in Wolfi's version order. A vulnerability that a later version fixes fails until
// the pin moves, which the weekly upgrade does, or a run of it by hand does at once.
// When Wolfi's index has no such version, the finding says so and which database lists
// it. One that no version fixes yet, which Chainguard marks pending an upstream fix,
// does not fail, since no move clears it; Binaries holds the Go binaries among the
// package's files to what they reach.
//
// Its receipt examines each pinned Wolfi package version that it judged, as
// pkg:apk/wolfi/<name>@<version>, and finds each with a vulnerability a later
// version fixes. A note says which day advisories.json was written.
// +check
// +cache="24h"
func (*VulnValidate) Packages(ctx context.Context, ws *dagger.Workspace) error {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun("vuln-validate packages", version)

	return notedReceipt(ctx, run, versionErr, func(run *sarif.Run) ([]note, error) {
		src, err := directory.Resolved(ctx, ws, packagesFiles)
		if err != nil {
			return nil, err
		}

		written, err := judgePackages(ctx, run, treedirectory.Tree{Directory: src})

		return dated(written), err
	})
}

// judgePackages fills run with the verdict of the Wolfi packages that workspace pins, and
// returns when the advisories it judged them by were written.
func judgePackages(ctx context.Context, run *sarif.Run, workspace tree.Tree) (string, error) {
	pins, err := khrespins.Marked(ctx, workspace)
	if err != nil {
		return "", err
	}

	pkgs := wolfiPackages(pins)
	if len(pkgs) == 0 {
		return "", errors.New("no Wolfi package is pinned, so this would judge nothing: " + leaveOut)
	}

	pinned := map[string][]string{}
	for _, p := range pkgs {
		pinned[p.name] = append(pinned[p.name], p.version)
	}

	answer, err := answerOf(ctx, workspace, wolfiSource, pinned)
	if err != nil {
		return "", err
	}

	fixes, err := decoded[wolfi.Fixes](answer)
	if err != nil {
		return "", err
	}

	unasked := answer.Unasked(pinned)
	pkgs = slices.DeleteFunc(pkgs, func(p wolfiPackage) bool {
		return slices.Contains(unasked, p.name)
	})

	found, err := packagesVerdict(pkgs, fixes)
	if err != nil {
		return "", err
	}

	examined := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		examined = append(examined, wolfiPURL(p.name, p.version))
	}

	outcome.Reported(run, outcome.KindPackage, examined...)
	judgePinned(run, found)

	return writtenOn(answer), unjudged(unasked)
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
func packagesVerdict(pkgs []wolfiPackage, fixes *wolfi.Fixes) ([]result, error) {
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
