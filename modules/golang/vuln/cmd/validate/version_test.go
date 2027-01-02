// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

const (
	wolfiPin  = tool + "=1.2.3-r4"
	filePin   = "https://github.com/o/r/releases/download/v1.2.3/tool@sha256:00"
	version   = "1.2.3"
	atVersion = "@" + version
	atLater   = "@1.2.4"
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
		"another version":       {atLater, wolfiPin, false},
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
		map[osv.Package]map[string]standing{ssl: {rsec1: fixed}})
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

// What no version fixes is noted once of the two versions that lock it, until each is accepted.
func TestVersionOfUnfixed(t *testing.T) {
	const newer = "0.11.0"

	one := lockFinding{
		kind: crateKind, owner: taplo, version: taploVersion, id: rsec1, dependency: lockedSSL,
	}
	two := one
	two.version = newer
	judged := judgedLocks{found: []lockFinding{one, two}}

	// A verdict says each once as well, and the versions to accept it at.
	for _, standing := range []standing{fixed, refused} {
		one.standing, two.standing = standing, standing

		got := lockVerdict(crateKind, []lockFinding{one, two}, nil, "")
		if len(got) != 1 || strings.Count(got[0].message, rsec1) != 1 ||
			!strings.Contains(got[0].message, "@"+newer) {
			t.Errorf("lockVerdict of standing %d = %+v, want one that says %s once, and accepts it at %s",
				standing, got, rsec1, newer)
		}
	}

	for name, tt := range map[string]struct {
		says []string
		want int
	}{
		"none":        {nil, 1},
		"one of them": {[]string{"@" + newer}, 1},
		"both":        {[]string{"@" + taploVersion, "@" + newer}, 0},
	} {
		products := make([]string, len(tt.says))
		for i, version := range tt.says {
			products[i] = crateKind.product(taplo) + version
		}

		acc, err := acceptedOf([]vex.Document{{
			File: vexFile, Document: kept(statement(rsec1, products...)),
		}})
		if err != nil {
			t.Fatal(err)
		}

		got := judged.unfixed(crateKind, acc)
		if len(got) != tt.want {
			t.Errorf("%s: unfixed = %+v, want %d notes", name, got, tt.want)
		}

		// A later version may be free of it, which a record can say with no fix.
		if len(got) == 1 && !strings.HasPrefix(got[0].text, "no record names a version that fixes ") {
			t.Errorf("%s: unfixed says %q, more than the records do", name, got[0].text)
		}

		if len(got) == 1 && strings.Count(got[0].text, rsec1) != 1 {
			t.Errorf("%s: unfixed says %q, want %s once", name, got[0].text, rsec1)
		}
	}
}

// A document that isn't the workspace's own list accepts for the version it names, and for no
// product that it gives no version, since another project's file may have the same name.
func TestVersionOfAnother(t *testing.T) {
	crate := lockFinding{
		kind: crateKind, owner: taplo, version: version, id: rsec1, standing: fixed,
	}

	for name, tt := range map[string]struct {
		version       string
		own, accepted bool
	}{
		"its version":          {version: atVersion, accepted: true},
		"another version":      {version: atLater},
		"no version":           {},
		"no version, own":      {own: true, accepted: true},
		"its version, own":     {version: atVersion, own: true, accepted: true},
		"another version, own": {version: atLater, own: true},
	} {
		doc := document(statement(go2, binaryProduct(tool)+tt.version),
			statement(rsec1, crateKind.product(taplo)+tt.version))
		if tt.own {
			doc = kept(doc.Statements...)
		}

		acc, err := acceptedOf([]vex.Document{{File: vexFile, Document: doc}})
		if err != nil {
			t.Fatal(err)
		}

		binary := finding{binary: tool, id: go2, pin: filePin}
		if got := len(reached([]finding{binary}, acc)) == 0; got != tt.accepted {
			t.Errorf("%s: the binary's is accepted: %t, want %t", name, got, tt.accepted)
		}

		locked := lockVerdict(crateKind, []lockFinding{crate}, acc, "")

		got := !slices.ContainsFunc(locked, func(r result) bool { return r.rule == ruleLockFixed })
		if got != tt.accepted {
			t.Errorf("%s: the crate's is accepted: %t, want %t", name, got, tt.accepted)
		}

		// Only the list's own statements have to hold.
		said := slices.ContainsFunc(locked, func(r result) bool {
			return r.rule == ruleAcceptanceOutlives
		})
		if said != (tt.own && !tt.accepted) {
			t.Errorf("%s: the crate's is said to outlive its finding: %t", name, said)
		}
	}
}

// A message names a product as a statement in any document may: at each version pinned. With
// none known, only the workspace's own list can accept it.
func TestAcceptable(t *testing.T) {
	const product = "pkg:npm/tool"

	for want, versions := range map[string][]string{
		product + atVersion:                                              {version},
		product + atVersion + " and " + product + "@2":                   {version, "2", version},
		product + ", in a document whose tooling is " + vex.KeptBy + ",": {""},
	} {
		if got := acceptable(product, versions...); got != want {
			t.Errorf("acceptable(%q) = %q, want %q", versions, got, want)
		}
	}

	// What it says is read back as the version pinned, whatever a tag holds.
	for _, v := range []string{version, "@scope/tool@1.2.3", "tool/v1.2.3", "v1.2.3+a%b"} {
		got, err := productEntry(acceptable(binaryProduct(tool), v))
		if err != nil || got.Binary != tool || got.Version != v {
			t.Errorf("acceptable at %q is read as %+v, %v", v, got, err)
		}
	}

	for pin, want := range map[string]string{
		wolfiPin: version, filePin: "v1.2.3", "": "",
		"https://github.com/o/r/releases/download/tool%2Fv1.2.3/tool@sha256:00": "v1.2.3",
	} {
		if got := (&finding{pin: pin}).version(); got != want {
			t.Errorf("version of %q = %q, want %q", pin, got, want)
		}
	}
}
