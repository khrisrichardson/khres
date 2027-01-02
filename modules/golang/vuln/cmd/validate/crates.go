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
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	cargolock "github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/lock"

	"dagger/vuln-validate/internal/dagger"
)

// cratesFiles is what Crates reads: any OpenVEX documents, which accept
// vulnerabilities, the pins, and the workspace's advisories, or, with none, osv.dev and
// crates.io, or the registry that the update policy names in its place, which change with no
// change here.
var cratesFiles = declaration.Files{
	Inputs: []string{
		vex.OptionalDocuments, khrespins.MarkedFiles, advisories.Recording, policy.File,
	},
	Network: true,
}

// Crates fails when a pinned crate locks a malicious release or one that a later version fixes.
//
// A known vulnerability in such a dependency fails unless an OpenVEX statement of
// the workspace accepts it for that crate: that the crate, as pkg:cargo/<name>,
// is not_affected, with why.
//
// cargo install --locked builds a crate with exactly the dependencies the Cargo.lock
// published in it locks, so those are what each pinned crate runs. The workspace's
// advisories.json says what each pinned version locks and which vulnerabilities affect
// that, and Crates reads no network. A crate that the file was not asked about ends it
// as could not run. Without the file Crates reads that Cargo.lock from the .crate file
// crates.io serves, or the registry that registryUrls of update-policy.yaml names in its
// place, checked against the SHA-256 in the registry's index, and asks osv.dev. One no
// version fixes yet, such as a notice that a crate is unmaintained, does not fail, and a
// note names it. A dependency that is a malicious release fails, fixed or not. One a
// later version fixes can only clear when the crate's own release locks that version, so
// the pin moves to such a release, or OpenVEX statements accept the crate's
// vulnerabilities by ID, with why. An accepted vulnerability fails once the crate's
// dependencies no longer have it, so the statements never outlive their findings, and a
// new ID fails until one accepts it.
//
// Its receipt examines each pinned crate version that it judged, as pkg:cargo/<name>@<version>, or,
// in a workspace that pins none, each file whose pins it read. It finds each crate with
// vulnerabilities no statement accepts, and each statement that accepts what no crate
// locks or gives no reason. A note says which day advisories.json was written.
// +check
// +cache="24h"
func (*VulnValidate) Crates(ctx context.Context, ws *dagger.Workspace) error {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun("vuln-validate crates", version)

	return notedReceipt(ctx, run, versionErr, func(run *sarif.Run) ([]note, error) {
		src, err := directory.Resolved(ctx, ws, cratesFiles)
		if err != nil {
			return nil, err
		}

		acc, err := readAccepted(ctx, src)
		if err != nil {
			return nil, err
		}

		pins, judged, err := pinnedCrateFindings(ctx, treedirectory.Tree{Directory: src})
		if err != nil {
			return nil, err
		}

		// A workspace need pin no crate, but one with no pin at all was not read.
		if len(pins) == 0 {
			return nil, errors.New("nothing is pinned, so this would judge nothing: " + leaveOut)
		}

		outcome.Reported(run, outcome.KindPackage, judged.examined...)

		if len(pinnedCrates(pins)) == 0 {
			outcome.Reported(run, outcome.KindFile, pinFiles(pins)...)
		}

		judgePinned(run,
			judged.verdict(crateKind, acc, "move the pin to a release that locks them"))

		return slices.Concat(dated(judged.written), judged.unfixed(crateKind, acc)),
			unjudged(judged.unasked)
	})
}

// pinnedCrateFindings returns the pins of workspace, and what is judged of the crates among
// them: the vulnerabilities of the dependencies each locks.
func pinnedCrateFindings(
	ctx context.Context, workspace tree.Tree,
) ([]marker.Pin, *judgedLocks, error) {
	pins, err := khrespins.Marked(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}

	crates := pinnedCrates(pins)
	if len(crates) == 0 {
		return pins, &judgedLocks{}, nil
	}

	pinned := map[string][]string{}
	for _, c := range crates {
		pinned[c.name] = append(pinned[c.name], c.version)
	}

	answer, err := answerOf(ctx, workspace, cratesSource, pinned)
	if err != nil {
		return nil, nil, err
	}

	section, err := decoded[marked.Section](answer)
	if err != nil {
		return nil, nil, err
	}

	judged := &judgedLocks{written: writtenOn(answer)}
	read := make([]pinnedCrate, 0, len(crates))
	locked := map[pinnedCrate][]osv.Package{}

	var all []osv.Package

	for _, c := range crates {
		locks, known := section.Locked[c.name+"@"+c.version]

		switch {
		case !known:
			judged.unasked = append(judged.unasked, "what "+c.name+" "+c.version+" locks")

			continue
		case locks == nil:
			return nil, nil, fmt.Errorf("crate %s %s: %w", c.name, c.version, cargolock.ErrNone)
		}

		judged.unasked = append(judged.unasked, answer.Unasked(locks)...)
		judged.examined = append(judged.examined, cratePURL(c))
		read = append(read, c)
		locked[c] = cratesOf(locks)
		all = append(all, locked[c]...)
	}

	slices.Sort(judged.unasked)
	judged.unasked = slices.Compact(judged.unasked)
	judged.found = crateFindings(read, locked, standingsIn(section, all))

	return pins, judged, nil
}

// cratesOf returns the crates of locks, by name, each with its versions, as osv.dev names
// them, in order.
func cratesOf(locks map[string][]string) []osv.Package {
	var out []osv.Package

	for _, name := range slices.Sorted(maps.Keys(locks)) {
		for _, version := range locks[name] {
			out = append(out, osv.Package{Ecosystem: osv.CratesIO, Name: name, Version: version})
		}
	}

	return out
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

// crateFindings returns, for each crate, the vulnerabilities of its locked
// dependencies, as known, standingsIn's answer, gives them, in order.
func crateFindings(
	crates []pinnedCrate,
	locked map[pinnedCrate][]osv.Package,
	known map[osv.Package]map[string]standing,
) []lockFinding {
	owners := make([]lockOwner, 0, len(crates))
	byOwner := map[lockOwner][]osv.Package{}

	for _, c := range crates {
		owners = append(owners, lockOwner(c))
		byOwner[lockOwner(c)] = locked[c]
	}

	return lockFindings(crateKind, owners, byOwner, known)
}

// semverAbove reports whether v is above base, both semantic versions, as crate
// and npm versions are.
func semverAbove(v, base string) bool {
	return semver.Compare("v"+v, "v"+base) > 0
}
