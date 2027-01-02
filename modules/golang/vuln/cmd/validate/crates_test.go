// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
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
	rsec1        = "RUSTSEC-1"
	rsec2        = "RUSTSEC-2"
	openssl      = "openssl"
	// lockedSSL is a version of it that a crate locks.
	lockedSSL = "openssl 0.10.66"
	// olderSSL is another that the same crate locks.
	olderSSL = "openssl 0.9.0"
)

// crateFindings has each vulnerability of what a crate locks, with its standing: a version is
// above the locked one as semantic versions are.
func TestCrateFindings(t *testing.T) {
	c := pinnedCrate{name: taplo, version: taploVersion}
	ssl := osv.Package{Ecosystem: osv.CratesIO, Name: openssl, Version: "0.10.66"}
	adler := osv.Package{Ecosystem: osv.CratesIO, Name: "adler", Version: "1.0.2"}
	older := osv.Package{Ecosystem: osv.CratesIO, Name: openssl, Version: "0.9.0"}
	known := map[osv.Package]map[string]standing{
		ssl:   {rsec1: fixed, rsec2: unfixed},
		adler: {"RUSTSEC-3": unfixed},
		older: {rsec1: unfixed, rsec2: refused},
	}

	want := []lockFinding{
		{
			kind: crateKind, owner: taplo, version: taploVersion, id: rsec1,
			dependency: lockedSSL, standing: fixed,
		},
		{
			kind: crateKind, owner: taplo, version: taploVersion, id: rsec1,
			dependency: olderSSL, standing: unfixed,
		},
		{
			kind: crateKind, owner: taplo, version: taploVersion, id: rsec2,
			dependency: lockedSSL, standing: unfixed,
		},
		{
			kind: crateKind, owner: taplo, version: taploVersion, id: rsec2,
			dependency: olderSSL, standing: refused,
		},
		{
			kind: crateKind, owner: taplo, version: taploVersion, id: "RUSTSEC-3",
			dependency: "adler 1.0.2", standing: unfixed,
		},
	}

	// Each package that has one is named once, in whatever order and how often it is locked.
	for _, locks := range [][]osv.Package{{ssl, adler, older}, {older, adler, ssl, older}} {
		got := crateFindings([]pinnedCrate{c}, map[pinnedCrate][]osv.Package{c: locks}, known)
		if !slices.Equal(got, want) {
			t.Errorf("crateFindings = %+v, want %+v", got, want)
		}
	}
}

// lockVerdict fails on a finding its crate's entry does not list and on an
// ID an entry lists that no finding has, and ignores a binary's entry and an
// npm tool's.
func TestLockVerdict(t *testing.T) {
	f1 := lockFinding{kind: crateKind, owner: taplo, id: rsec1, dependency: lockedSSL}
	f2 := lockFinding{
		kind: crateKind, owner: taplo, version: "0.9.3", id: rsec2, dependency: "tokio 1.36.0",
	}
	none, bad := f1, f2
	f1.standing, f2.standing = fixed, fixed
	none.standing, bad.standing = unfixed, refused
	entry := func(ids ...string) accepted {
		return accepted{Crate: taplo, IDs: ids, Reason: why, Kept: true}
	}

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
				"pkg:cargo/taplo-cli@0.9.3 is not_affected",
			},
		},
		"no entry": {found: []lockFinding{f1}, want: []string{"RUSTSEC-1 in openssl 0.10.66"}},
		"unfixed":  {found: []lockFinding{none}},
		"unfixed and accepted": {
			found: []lockFinding{none}, acc: []accepted{entry(rsec1)},
		},
		"malicious": {
			found: []lockFinding{f1, bad},
			want: []string{
				"pkg:cargo/taplo-cli: " + ruleLockRefused, "(RUSTSEC-2 of tokio 1.36.0)",
				"pkg:cargo/taplo-cli: " + ruleLockFixed, "(RUSTSEC-1 in openssl 0.10.66)",
			},
		},
		"malicious and accepted": {
			found: []lockFinding{bad}, acc: []accepted{entry(rsec2)},
		},
		"stale ID": {
			found: []lockFinding{f1}, acc: []accepted{entry(rsec1, rsec2)},
			want: []string{ruleAcceptanceOutlives, "no longer locks a dependency with RUSTSEC-2"},
		},
		"empty reason": {
			found: []lockFinding{f1},
			acc:   []accepted{{Crate: taplo, IDs: []string{rsec1}, Reason: " ", Kept: true}},
			want:  []string{ruleAcceptanceUnreasoned, "crate taplo-cli has no reason"},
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
