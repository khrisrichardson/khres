// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

const (
	wolfiPin  = tool + "=1.2.3-r4"
	filePin   = "https://github.com/o/r/releases/download/v1.2.3/tool@sha256:00"
	atVersion = "@1.2.3"
	vexFile   = "a.json"
)

// A statement that names a version accepts for that one alone, however the pin writes it, and
// one that names none for every version.
func TestVersionOfBinary(t *testing.T) {
	for name, tt := range map[string]struct {
		says, pin string
		want      bool
	}{
		"none stated":           {"", wolfiPin, true},
		"none stated or pinned": {"", "", true},
		"none pinned":           {atVersion, "", false},
		"a package":             {atVersion, wolfiPin, true},
		"a package's build":     {"@1.2.3-r4", wolfiPin, true},
		"another build":         {"@1.2.3-r5", wolfiPin, false},
		"another version":       {"@1.2.4", wolfiPin, false},
		"a tag":                 {"@v1.2.3", filePin, true},
		"a tag, with no v":      {atVersion, filePin, true},
		"another tag":           {"@v1.2.30", filePin, false},
		"a tag in a directory": {
			atVersion, "https://github.com/o/r/releases/download/tool%2Fv1.2.3/tool@sha256:00", true,
		},
		"a file of no release": {atVersion, "https://example.com/v1.2.3/tool@sha256:00", false},
	} {
		doc := kept(statement(go2, binaryProduct(tool)+tt.says))

		acc, err := acceptedOf([]vex.Document{{File: vexFile, Document: doc}})
		if err != nil {
			t.Fatal(err)
		}

		found := []finding{{binary: tool, id: go2, pin: tt.pin}}

		if got := len(reached(found, acc)) == 0; got != tt.want {
			t.Errorf("%s: accepted %v, want %v", name, got, tt.want)
		}

		if got := len(outlived(found, acc)) == 0; got != tt.want {
			t.Errorf("%s: outlived is %v, want %v", name, !got, !tt.want)
		}

		changed, err := prune(doc, found, nil)
		if err != nil || changed == tt.want {
			t.Errorf("%s: prune = %v, %v; want %v", name, changed, err, !tt.want)
		}
	}
}

// Two versions of a crate are each accepted by a statement of their own, and what is said of
// one leaves the other's finding.
func TestVersionOfLock(t *testing.T) {
	const newer = "0.11.0"

	ssl := osv.Package{Ecosystem: osv.CratesIO, Name: "openssl", Version: "0.10.66"}
	old, latest := pinnedCrate{taplo, taploVersion}, pinnedCrate{taplo, newer}

	found := crateFindings([]pinnedCrate{old, latest},
		map[pinnedCrate][]osv.Package{old: {ssl}, latest: {ssl}},
		map[osv.Package]map[string][]string{ssl: {rsec1: {"0.10.70"}}})
	if len(found) != 2 {
		t.Fatalf("crateFindings = %+v, want one for each version", found)
	}

	for name, tt := range map[string]struct {
		says []string
		want []string
	}{
		"every version": {[]string{""}, nil},
		"both":          {[]string{"@" + taploVersion, "@" + newer}, nil},
		"one of them":   {[]string{"@" + newer}, []string{ruleLockFixed}},
		"one not pinned": {
			[]string{"@" + taploVersion, "@" + newer, "@0.1.0"}, []string{ruleAcceptanceOutlives},
		},
	} {
		products := make([]string, len(tt.says))
		for i, version := range tt.says {
			products[i] = crateKind.product(taplo) + version
		}

		doc := kept(statement(rsec1, products...))

		acc, err := acceptedOf([]vex.Document{{File: vexFile, Document: doc}})
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, r := range lockVerdict(crateKind, found, acc, "") {
			got = append(got, r.rule)
		}

		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: lockVerdict = %v, want %v", name, got, tt.want)
		}

		changed, err := prune(doc, nil, map[lockKind]judgedLocks{crateKind: {found: found}})

		outlives := slices.Contains(tt.want, ruleAcceptanceOutlives)
		if err != nil || changed != outlives {
			t.Errorf("%s: prune = %v, %v; want %v", name, changed, err, outlives)
		}
	}
}

// What another project's document says of one version of a pin isn't held to what is found,
// since it says nothing of the version pinned.
func TestVersionAnswerable(t *testing.T) {
	doc := document(statement(go2, binaryProduct(tool)+"@1.0.0"), statement(go1, binaryProduct(tool)))

	acc, err := acceptedOf([]vex.Document{{File: vexFile, Document: doc}})
	if err != nil {
		t.Fatal(err)
	}

	if got := answerable(acc, []string{tool}); len(got) != 1 || got[0].ID != go1 {
		t.Errorf("answerable = %+v, want the one of no version", got)
	}
}
