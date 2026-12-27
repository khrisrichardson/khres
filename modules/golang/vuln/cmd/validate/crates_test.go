// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

// Values the crate tests share.
const (
	taplo = "taplo-cli"
	// taploVersion is a version the tests pin it at.
	taploVersion = "0.10.0"
	taploLock    = "taplo-cli-0.10.0/Cargo.lock"
	rsec1        = "RUSTSEC-1"
	rsec2        = "RUSTSEC-2"
	openssl      = "openssl"
)

// checksum reads the SHA-256 of the asked version's line, and fails on a
// version the index does not list.
func TestChecksum(t *testing.T) {
	index := []byte(`{"name":"taplo-cli","vers":"0.9.3","cksum":"aa"}` + "\n" +
		`{"name":"taplo-cli","vers":"0.10.0","cksum":"bb"}` + "\n")
	if got, err := checksum(index, "0.10.0"); err != nil || got != "bb" {
		t.Errorf("checksum = %q, %v; want bb", got, err)
	}

	if _, err := checksum(index, "0.11.0"); err == nil {
		t.Error("checksum found a version the index does not list")
	}
}

// crate returns a gzipped tar archive holding files, as a .crate file does.
func crate(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buf bytes.Buffer

	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	for _, name := range slices.Sorted(maps.Keys(files)) {
		h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name]))}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}

		if _, err := tw.Write([]byte(files[name])); err != nil {
			t.Fatal(err)
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// lockFile reads the crate's own top-level Cargo.lock, not one of a nested
// package, and fails on a crate that publishes none.
func TestLockFile(t *testing.T) {
	file := crate(t, map[string]string{
		"taplo-cli-0.10.0/Cargo.toml":      "",
		"taplo-cli-0.10.0/fuzz/Cargo.lock": "nested",
		taploLock:                          "top",
	})
	if got, err := lockFile(file, taploLock); err != nil || string(got) != "top" {
		t.Errorf("lockFile = %q, %v; want top", got, err)
	}

	bare := crate(t, map[string]string{"taplo-cli-0.10.0/Cargo.toml": ""})
	if _, err := lockFile(bare, taploLock); err == nil {
		t.Error("lockFile found a Cargo.lock in a crate that publishes none")
	}
}

// lockedPackages keeps the packages from crates.io, by either of the sources
// cargo writes for it, and leaves out the crate itself and git dependencies.
func TestLockedPackages(t *testing.T) {
	lock := `version = 4

[[package]]
name = "taplo-cli"
version = "0.10.0"

[[package]]
name = "openssl"
version = "0.10.66"
source = "registry+https://github.com/rust-lang/crates.io-index"
checksum = "00"

[[package]]
name = "tokio"
version = "1.36.0"
source = "sparse+https://index.crates.io/"

[[package]]
name = "forked"
version = "0.1.0"
source = "git+https://example.com/forked#abc"
`

	got, err := lockedPackages([]byte(lock))
	if err != nil {
		t.Fatal(err)
	}

	want := []osv.Package{
		{Ecosystem: osv.CratesIO, Name: openssl, Version: "0.10.66"},
		{Ecosystem: osv.CratesIO, Name: "tokio", Version: "1.36.0"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("lockedPackages = %+v, want %+v", got, want)
	}
}

// A Cargo.lock of each version cargo writes is read, and one of another is refused
// by its version, though its packages look the same.
func TestLockedPackagesVersion(t *testing.T) {
	const locked = `
[[package]]
name = "openssl"
version = "0.10.66"
source = "registry+https://github.com/rust-lang/crates.io-index"
`

	for _, version := range []string{"", "version = 3\n", "version = 4\n"} {
		if got, err := lockedPackages([]byte(version + locked)); err != nil || len(got) != 1 {
			t.Errorf("lockedPackages with %q = %+v, %v; want one package", version, got, err)
		}
	}

	_, err := lockedPackages([]byte("version = 5\n" + locked))
	if err == nil || !strings.Contains(err.Error(), "version 5, and only 1 to 4") {
		t.Errorf("lockedPackages of version 5 = %v, want an error naming it and those known", err)
	}
}

// crateFindings keeps a vulnerability a version above the locked one fixes,
// compared as semantic versions, and leaves out one with no fix or a fix below.
func TestCrateFindings(t *testing.T) {
	c := pinnedCrate{name: taplo, version: taploVersion}
	ssl := osv.Package{Ecosystem: osv.CratesIO, Name: openssl, Version: "0.10.66"}
	adler := osv.Package{Ecosystem: osv.CratesIO, Name: "adler", Version: "1.0.2"}
	fixed := map[osv.Package]map[string][]string{
		// 0.10.9 is below 0.10.66 as a version, but above it as a string.
		ssl:   {rsec1: {"0.10.70"}, rsec2: {"0.10.9"}},
		adler: {"RUSTSEC-3": nil},
	}
	got := crateFindings([]pinnedCrate{c}, map[pinnedCrate][]osv.Package{c: {ssl, adler}}, fixed)

	want := []lockFinding{{kind: crateKind, owner: taplo, id: rsec1, dependency: "openssl 0.10.66"}}
	if !slices.Equal(got, want) {
		t.Errorf("crateFindings = %+v, want %+v", got, want)
	}
}

// lockVerdict fails on a finding its crate's entry does not list and on an
// ID an entry lists that no finding has, and ignores a binary's entry and an
// npm tool's.
func TestLockVerdict(t *testing.T) {
	f1 := lockFinding{kind: crateKind, owner: taplo, id: rsec1, dependency: "openssl 0.10.66"}
	f2 := lockFinding{kind: crateKind, owner: taplo, id: rsec2, dependency: "tokio 1.36.0"}
	entry := func(ids ...string) accepted { return accepted{Crate: taplo, IDs: ids, Reason: why} }

	tests := map[string]struct {
		found []lockFinding
		acc   []accepted
		want  []string
	}{
		"no findings":    {},
		"all accepted":   {found: []lockFinding{f1, f2}, acc: []accepted{entry(rsec1, rsec2)}},
		"binary ignored": {acc: []accepted{{Binary: tool, ID: go1, Reason: why}}},
		"npm ignored": {
			found: []lockFinding{{kind: npmKind, owner: taplo, id: rsec1}},
			acc:   []accepted{{Npm: taplo, IDs: []string{rsec2}, Reason: why}},
		},
		"unlisted": {
			found: []lockFinding{f1, f2}, acc: []accepted{entry(rsec1)},
			want: []string{
				"pkg:cargo/taplo-cli: " + ruleLockFixed, "RUSTSEC-2 in tokio 1.36.0",
				"pkg:cargo/taplo-cli is not_affected",
			},
		},
		"no entry": {found: []lockFinding{f1}, want: []string{"RUSTSEC-1 in openssl 0.10.66"}},
		"stale ID": {
			found: []lockFinding{f1}, acc: []accepted{entry(rsec1, rsec2)},
			want: []string{ruleAcceptanceOutlives, "no longer locks a dependency with RUSTSEC-2"},
		},
		"empty reason": {
			found: []lockFinding{f1}, acc: []accepted{{Crate: taplo, IDs: []string{rsec1}, Reason: " "}},
			want: []string{ruleAcceptanceUnreasoned, "crate taplo-cli has no reason"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := described(lockVerdict(crateKind, tt.found, tt.acc, "move the pin"))
			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("lockVerdict = %v, want nil", err)
				}

				return
			}

			for _, w := range tt.want {
				if err == nil || !strings.Contains(err.Error(), w) {
					t.Errorf("lockVerdict = %v, want it to mention %q", err, w)
				}
			}
		})
	}
}
