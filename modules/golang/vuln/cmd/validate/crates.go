// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	cargolock "github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/lock"

	"dagger/vuln-validate/internal/dagger"
)

// cratesFiles is what Crates reads: any OpenVEX documents, which accept
// vulnerabilities, the pins, and crates.io and osv.dev, which change with no
// change here.
var cratesFiles = declaration.Files{
	Inputs:  []string{vex.OptionalDocuments, khrespins.MarkedFiles},
	Network: true,
}

// Crates fails when a pinned crate locks a dependency that a later version fixes.
//
// A known vulnerability in such a dependency fails unless an OpenVEX statement of
// the workspace accepts it for that crate: that the crate, as pkg:cargo/<name>,
// is not_affected, with why.
//
// cargo install --locked builds a crate with exactly the dependencies the
// Cargo.lock published in it locks, so those are what each pinned crate runs.
// Crates reads that Cargo.lock from the .crate file crates.io serves, checked
// against the SHA-256 in the crates.io index, and asks osv.dev, in one query,
// which vulnerabilities affect each locked version. One no version fixes yet,
// such as a notice that a crate is unmaintained, does not fail. One a later
// version fixes can only clear when the crate's own release locks that version,
// so the pin moves to such a release, or OpenVEX statements accept the crate's
// vulnerabilities by ID, with why. An accepted vulnerability fails once the
// crate's dependencies no longer have it, so the statements never outlive their
// findings, and a new ID fails until one accepts it.
//
// Its receipt examines each pinned crate version, as pkg:cargo/<name>@<version>, or,
// in a workspace that pins none, each file whose pins it read. It finds each crate with
// vulnerabilities no statement accepts, and each statement that accepts what no crate
// locks or gives no reason.
// +check
// +cache="24h"
func (*VulnValidate) Crates(ctx context.Context, ws *dagger.Workspace) error {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun("vuln-validate crates", version)

	return receipt(ctx, run, versionErr, func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, cratesFiles)
		if err != nil {
			return err
		}

		acc, err := readAccepted(ctx, src)
		if err != nil {
			return err
		}

		pins, crates, found, err := pinnedCrateFindings(ctx, src)
		if err != nil {
			return err
		}

		examined := make([]string, 0, len(crates))
		for _, c := range crates {
			examined = append(examined, cratePURL(c))
		}

		outcome.Reported(run, outcome.KindPackage, examined...)

		if len(crates) == 0 {
			outcome.Reported(run, outcome.KindFile, pinFiles(pins)...)
		}

		judgePinned(run,
			lockVerdict(crateKind, found, acc, "move the pin to a release that locks them"))

		return nil
	})
}

// pinnedCrateFindings returns the pins of src, each crate version among them, and the
// vulnerabilities a later version fixes in the dependencies each locks. A workspace need
// pin no crate, but one with no pin at all was not read.
func pinnedCrateFindings(
	ctx context.Context, src *dagger.Directory,
) ([]marker.Pin, []pinnedCrate, []lockFinding, error) {
	pins, err := khrespins.Marked(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, nil, nil, err
	}

	if len(pins) == 0 {
		return nil, nil, nil, errors.New("nothing is pinned; the search must be wrong")
	}

	crates := pinnedCrates(pins)
	if len(crates) == 0 {
		return pins, nil, nil, nil
	}

	locked := map[pinnedCrate][]osv.Package{}
	read := make([]pinnedCrate, 0, len(crates))

	var all []osv.Package

	for _, c := range crates {
		lock, lockErr := cargoLock(ctx, fetch.RetryClient, c)
		if lockErr != nil {
			return nil, nil, nil, fmt.Errorf("crate %s %s: %w", c.name, c.version, lockErr)
		}

		read = append(read, c)
		locked[c] = lock
		all = append(all, lock...)
	}

	fixed, err := osv.FixedAt(ctx, fetch.RetryClient, all)
	if err != nil {
		return nil, nil, nil, err
	}

	return pins, read, crateFindings(crates, locked, fixed), nil
}

// pinFiles returns the files that hold pins, once each, in order.
func pinFiles(pins []marker.Pin) []string {
	files := make([]string, len(pins))
	for i := range pins {
		files[i] = pins[i].File
	}

	slices.Sort(files)

	return slices.Compact(files)
}

// pinnedCrate is a version of a crate a YAML or Go file pins.
type pinnedCrate struct {
	name, version string
}

// pinnedCrates returns every crate version pins name, once each, in order, by
// their markers.
func pinnedCrates(pins []marker.Pin) []pinnedCrate {
	seen := map[pinnedCrate]bool{}

	for i := range pins {
		if name, ok := pins[i].Of("cargo", ""); ok {
			seen[pinnedCrate{name: name, version: pins[i].Version}] = true
		}
	}

	return slices.SortedFunc(maps.Keys(seen), func(a, b pinnedCrate) int {
		return strings.Compare(a.name+" "+a.version, b.name+" "+b.version)
	})
}

// cargoLock returns the crates.io packages the Cargo.lock published in c locks, as osv.dev
// names them, reading the .crate file with client.
func cargoLock(ctx context.Context, client *http.Client, c pinnedCrate) ([]osv.Package, error) {
	packages, err := cargolock.Published(ctx, client, c.name, c.version)
	if err != nil {
		return nil, fmt.Errorf("what it locks: %w", err)
	}

	out := make([]osv.Package, len(packages))
	for i, p := range packages {
		out[i] = osv.Package{Ecosystem: osv.CratesIO, Name: p.Name, Version: p.Version}
	}

	return out, nil
}

// crateFindings returns, for each crate, the vulnerabilities of its locked
// dependencies that a version above the locked one fixes, as fixed, FixedAt's
// answer, gives them, in order.
func crateFindings(
	crates []pinnedCrate,
	locked map[pinnedCrate][]osv.Package,
	fixed map[osv.Package]map[string][]string,
) []lockFinding {
	names := make([]string, 0, len(crates))

	byName := map[string][]osv.Package{}
	for _, c := range crates {
		if _, seen := byName[c.name]; !seen {
			names = append(names, c.name)
		}

		byName[c.name] = append(byName[c.name], locked[c]...)
	}

	return lockFindings(crateKind, names, byName, fixed)
}

// semverAbove reports whether v is above base, both semantic versions, as crate
// and npm versions are.
func semverAbove(v, base string) bool {
	return semver.Compare("v"+v, "v"+base) > 0
}
