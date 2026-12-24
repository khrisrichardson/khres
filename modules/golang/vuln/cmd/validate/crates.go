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
	cargo "github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"

	"dagger/vuln-validate/internal/dagger"
)

// cratesFiles is what Crates reads: any OpenVEX documents, which accept
// vulnerabilities, the pins, and crates.io and osv.dev, which change with no
// change here.
var cratesFiles = declaration.Files{
	Inputs:  []string{vex.OptionalDocuments, khrespins.Files},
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
// Its receipt examines each pinned crate version, as pkg:cargo/<name>@<version>,
// and finds each crate with vulnerabilities no statement accepts, and each
// statement that accepts what no crate locks or gives no reason.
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

		crates, found, err := pinnedCrateFindings(ctx, src)
		if err != nil {
			return err
		}

		examined := make([]string, 0, len(crates))
		for _, c := range crates {
			examined = append(examined, cratePURL(c))
		}

		outcome.Reported(run, outcome.KindPackage, examined...)
		judgePinned(run,
			lockVerdict(crateKind, found, acc, "move the pin to a release that locks them"))

		return nil
	})
}

// pinnedCrateFindings returns each crate version src pins, and the
// vulnerabilities a later version fixes in the dependencies each locks.
func pinnedCrateFindings(
	ctx context.Context, src *dagger.Directory,
) ([]pinnedCrate, []lockFinding, error) {
	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, nil, err
	}

	crates, err := pinnedCrates(pins)
	if err != nil {
		return nil, nil, err
	}

	if len(crates) == 0 {
		return nil, nil, errors.New("no crate is pinned; the search must be wrong")
	}

	locked := map[pinnedCrate][]osv.Package{}
	read := make([]pinnedCrate, 0, len(crates))

	var all []osv.Package

	for _, c := range crates {
		lock, lockErr := cargoLock(ctx, fetch.RetryClient, c)
		if lockErr != nil {
			return nil, nil, fmt.Errorf("crate %s %s: %w", c.name, c.version, lockErr)
		}

		read = append(read, c)
		locked[c] = lock
		all = append(all, lock...)
	}

	fixed, err := osv.FixedAt(ctx, fetch.RetryClient, all)
	if err != nil {
		return nil, nil, err
	}

	return read, crateFindings(crates, locked, fixed), nil
}

// pinnedCrate is a version of a crate a YAML file pins.
type pinnedCrate struct {
	name, version string
}

// pinnedCrates returns every crate version pins name, once each, in order, by
// the setters that pin a crate's whole version, as cargo's API reads them.
func pinnedCrates(pins []khrespins.Pin) ([]pinnedCrate, error) {
	seen := map[pinnedCrate]bool{}

	for i := range pins {
		p := &pins[i]
		if !cargo.IsSetter(p.Setter) {
			continue
		}

		name, err := cargo.NameFromURL(p.Setter)
		if err != nil {
			return nil, err
		}

		seen[pinnedCrate{name: name, version: p.Pinned()}] = true
	}

	return slices.SortedFunc(maps.Keys(seen), func(a, b pinnedCrate) int {
		return strings.Compare(a.name+" "+a.version, b.name+" "+b.version)
	}), nil
}

// maxCrate caps a .crate file and a crate's index file.
const maxCrate = 64 << 20

// cargoLock returns the crates.io packages the Cargo.lock published in c locks,
// reading the .crate file with client and checking it against the index.
func cargoLock(ctx context.Context, client *http.Client, c pinnedCrate) ([]osv.Package, error) {
	index, err := get(ctx, client, cargo.Index+"/"+cargo.IndexPath(c.name))
	if err != nil {
		return nil, err
	}

	sum, err := checksum(index, c.version)
	if err != nil {
		return nil, err
	}

	file, err := get(ctx, client, cargo.DownloadURL(c.name, c.version))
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

// get returns the body of address, which must answer 200, read with client.
func get(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", address, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCrate+1))
	if err != nil {
		return nil, err
	}

	if len(body) > maxCrate {
		return nil, fmt.Errorf("GET %s: more than %d bytes", address, maxCrate)
	}

	return body, nil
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
		return "", err
	}

	return "", fmt.Errorf("the index has no version %s", version)
}

// lockFile returns the file at path in crate, a gzipped tar archive.
func lockFile(crate []byte, path string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(crate))
	if err != nil {
		return nil, err
	}

	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf(
				"the crate publishes no %s, so cargo install --locked locks nothing", path)
		}

		if err != nil {
			return nil, err
		}

		if h.Name == path {
			return io.ReadAll(io.LimitReader(tr, maxCrate))
		}
	}
}

// cratesRegistry is the source a Cargo.lock gives a package from crates.io.
const cratesRegistry = "registry+https://github.com/rust-lang/crates.io-index"

// lockedPackages returns the crates.io packages lock, a Cargo.lock, locks,
// leaving out the crate itself and any from another source, such as git.
func lockedPackages(lock []byte) ([]osv.Package, error) {
	var file struct {
		Package []struct {
			Name    string `toml:"name"`
			Version string `toml:"version"`
			Source  string `toml:"source"`
		} `toml:"package"`
	}
	if err := toml.Unmarshal(lock, &file); err != nil {
		return nil, fmt.Errorf("the crate's Cargo.lock: %w", err)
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
