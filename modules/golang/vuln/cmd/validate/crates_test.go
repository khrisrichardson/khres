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
)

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

	want := []lockFinding{{
		kind: crateKind, owner: taplo, version: taploVersion, id: rsec1, dependency: "openssl 0.10.66",
	}}
	if !slices.Equal(got, want) {
		t.Errorf("crateFindings = %+v, want %+v", got, want)
	}
}

// lockVerdict fails on a finding its crate's entry does not list and on an
// ID an entry lists that no finding has, and ignores a binary's entry and an
// npm tool's.
func TestLockVerdict(t *testing.T) {
	f1 := lockFinding{kind: crateKind, owner: taplo, id: rsec1, dependency: "openssl 0.10.66"}
	f2 := lockFinding{
		kind: crateKind, owner: taplo, version: "0.9.3", id: rsec2, dependency: "tokio 1.36.0",
	}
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
