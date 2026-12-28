// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/pelletier/go-toml/v2"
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
	cargo "github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"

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

// maxCrate caps a .crate file and a crate's index file.
const maxCrate = 64 << 20

// cargoLock returns the crates.io packages the Cargo.lock published in c locks,
// reading the .crate file with client and checking it against the index.
func cargoLock(ctx context.Context, client *http.Client, c pinnedCrate) ([]osv.Package, error) {
	index, _, err := fetch.Get(ctx, client, cargo.Index+"/"+cargo.IndexPath(c.name), nil, maxCrate)
	if err != nil {
		return nil, err
	}

	sum, err := checksum(index, c.version)
	if err != nil {
		return nil, err
	}

	file, _, err := fetch.Get(ctx, client, cargo.DownloadURL(c.name, c.version), nil, maxCrate)
	if err != nil {
		return nil, err
	}

	if got := sha256.Sum256(file); hex.EncodeToString(got[:]) != sum {
		return nil, fmt.Errorf("the .crate file's SHA-256 is %x, not the index's %s", got, sum)
	}

	lock, err := lockFile(file, c.name+"-"+c.version+"/Cargo.lock")
	if err != nil {
		return nil, err
	}

	return lockedPackages(lock)
}

// checksum returns the SHA-256 of version's .crate file, from its line in
// index, a crate's file in the sparse index.
func checksum(index []byte, version string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(index))
	sc.Buffer(nil, len(index)+1)

	for sc.Scan() {
		var line struct {
			Version  string `json:"vers"`
			Checksum string `json:"cksum"`
		}
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			return "", fmt.Errorf("index: %w", err)
		}

		if line.Version == version {
			return line.Checksum, nil
		}
	}

	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("read the index: %w", err)
	}

	return "", fmt.Errorf("the index has no version %s", version)
}

// lockFile returns the file at path in crate, a gzipped tar archive.
func lockFile(crate []byte, path string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(crate))
	if err != nil {
		return nil, fmt.Errorf("open the crate: %w", err)
	}

	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf(
				"the crate publishes no %s, so cargo install --locked locks nothing", path)
		}

		if err != nil {
			return nil, fmt.Errorf("read the crate: %w", err)
		}

		if h.Name == path {
			contents, readErr := io.ReadAll(io.LimitReader(tr, maxCrate))
			if readErr != nil {
				return nil, fmt.Errorf("read %s: %w", path, readErr)
			}

			return contents, nil
		}
	}
}

// cratesRegistry is the source a Cargo.lock gives a package from crates.io.
const cratesRegistry = "registry+https://github.com/rust-lang/crates.io-index"

// cargoLockVersions are the versions of a Cargo.lock whose packages
// lockedPackages reads. Cargo writes none in one of version 1 or 2, which reads
// as 0.
var cargoLockVersions = []int{0, 3, 4}

// lockedPackages returns the crates.io packages lock, a Cargo.lock, locks,
// leaving out the crate itself and any from another source, such as git. One of
// a version not in cargoLockVersions is an error, since what it reads there may
// not be all the crate locks.
func lockedPackages(lock []byte) ([]osv.Package, error) {
	var file struct {
		Version int `toml:"version"`
		Package []struct {
			Name    string `toml:"name"`
			Version string `toml:"version"`
			Source  string `toml:"source"`
		} `toml:"package"`
	}
	if err := toml.Unmarshal(lock, &file); err != nil {
		return nil, fmt.Errorf("the crate's Cargo.lock: %w", err)
	}

	if !slices.Contains(cargoLockVersions, file.Version) {
		return nil, fmt.Errorf("the crate's Cargo.lock is of version %d, and only 1 to 4 are known",
			file.Version)
	}

	var out []osv.Package

	for _, p := range file.Package {
		if p.Source == cratesRegistry || p.Source == "sparse+"+cargo.Index+"/" {
			out = append(out, osv.Package{Ecosystem: osv.CratesIO, Name: p.Name, Version: p.Version})
		}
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
