// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
)

// statement returns a not_affected statement of id for each of products.
func statement(id string, products ...string) openvex.Statement {
	s := openvex.Statement{
		Vulnerability:   openvex.Vulnerability{Name: openvex.VulnerabilityID(id)},
		Status:          openvex.StatusNotAffected,
		ImpactStatement: why,
	}
	for _, p := range products {
		s.Products = append(s.Products, openvex.Product{ID: p})
	}

	return s
}

// document returns an OpenVEX document of statements.
func document(statements ...openvex.Statement) *openvex.Document {
	return &openvex.Document{
		Context:    openvex.Context,
		Version:    1,
		Statements: statements,
	}
}

// statementIDs returns each vulnerability and product doc's statements name,
// in order.
func statementIDs(doc *openvex.Document) []string {
	var out []string

	for i := range doc.Statements {
		s := &doc.Statements[i]
		for _, p := range s.Products {
			out = append(out, string(s.Vulnerability.Name)+" "+p.ID)
		}
	}

	return out
}

// TestPrune checks that prune drops each product and statement that no longer
// holds, keeps the rest, a statement of another status included, and reports
// no change when nothing is dropped.
func TestPrune(t *testing.T) {
	cosign, grype, syft := binaryProduct("cosign"), binaryProduct("grype"), binaryProduct("syft")
	crate, other := crateKind.product(taplo), crateKind.product("other")

	affected := statement("GO-2026-0009", cosign)
	affected.Status = openvex.StatusAffected

	all := func() *openvex.Document {
		return document(
			statement("GO-2026-0001", cosign, grype),
			statement("GO-2026-0003", syft),
			statement("GHSA-0001", crate),
			statement("RUSTSEC-0002", crate, other),
			affected,
		)
	}

	binaries := make([]finding, 0, 3)
	binaries = append(binaries,
		finding{binary: "cosign", id: reachedVulnerability},
		finding{binary: "syft", id: "GO-2026-0003", fixed: true})
	crates := make([]lockFinding, 0, 3)
	crates = append(crates, lockFinding{kind: crateKind, owner: taplo, id: "GHSA-0001"})

	doc := all()

	locked := map[lockKind]judgedLocks{crateKind: {found: crates}}

	changed, err := prune(doc, binaries, locked)
	if err != nil || !changed {
		t.Fatalf("prune = %v, %v; want a change", changed, err)
	}

	want := []string{
		"GO-2026-0001 " + cosign, "GHSA-0001 " + crate, "GO-2026-0009 " + cosign,
	}
	if got := statementIDs(doc); !slices.Equal(got, want) {
		t.Errorf("prune left %v, want %v", got, want)
	}

	binaries[1].fixed = false
	binaries = append(binaries, finding{binary: "grype", id: "GO-2026-0001"})
	crates = append(crates,
		lockFinding{kind: crateKind, owner: taplo, id: "RUSTSEC-0002"},
		lockFinding{kind: crateKind, owner: "other", id: "RUSTSEC-0002"})
	locked[crateKind] = judgedLocks{found: crates}

	doc = all()
	if changed, err = prune(doc, binaries, locked); err != nil || changed {
		t.Errorf("prune keeping all = %v, %v; want no change", changed, err)
	}

	doc = document(statement("GO-1", "pkg:pypi/x"))
	if _, err = prune(doc, nil, nil); err == nil {
		t.Error("prune of a pkg:pypi product = nil, want an error")
	}
}

// TestFoundIn checks which statements are kept in a workspace that pins nothing of some
// kinds: of such a kind none, and of a kind that is there those that hold, or all while it
// was not judged. It scans no binary, since none is pinned.
func TestFoundIn(t *testing.T) {
	offline(t)

	npm := npmID + " " + npmKind.product(lockedTool)
	crate := crateID + " " + crateKind.product(pinnedTool)

	lock := lockedWorkspace()[npmLockFile]
	fixed := strings.Replace(lock, oldVersion, "1.1.0", 1)
	pin := pinOf("pkg:cargo/"+pinnedTool, oldVersion)

	for name, c := range map[string]struct {
		workspace tree.Files
		want      []string
	}{
		"nothing is pinned": {workspace: tree.Files{}},
		"an npm tool's lock has the vulnerability": {
			workspace: tree.Files{npmLockFile: lock, advisories.Recording: recordedAdvisories()},
			want:      []string{npm},
		},
		"an npm tool's lock has the fix": {
			workspace: tree.Files{npmLockFile: fixed, advisories.Recording: recordedAdvisories()},
		},
		"advisories.json was not asked about an npm tool's lock": {
			workspace: tree.Files{npmLockFile: fixed, advisories.Recording: notAsked},
			want:      []string{npm},
		},
		"every npm package is from another registry": {
			workspace: tree.Files{
				npmLockFile: fixed, "a/.npmrc": "registry=https://npm.example.com/",
			},
			want: []string{npm},
		},
		"a crate locks the vulnerability": {
			workspace: tree.Files{pinsFile: pin, advisories.Recording: recordedAdvisories()},
			want:      []string{crate},
		},
		"advisories.json was not asked about a crate": {
			workspace: tree.Files{pinsFile: pin, advisories.Recording: notAsked},
			want:      []string{crate},
		},
	} {
		binaries, locked, err := foundIn(t.Context(), nil, c.workspace)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		doc := document(
			statement("GO-1", binaryProduct("gone")),
			statement(npmID, npmKind.product(lockedTool)),
			statement(crateID, crateKind.product(pinnedTool)),
		)

		changed, err := prune(doc, binaries, locked)
		if got := statementIDs(doc); err != nil || !changed || !slices.Equal(got, c.want) {
			t.Errorf("%s: prune = %v, %v, and left %q; want %q", name, changed, err, got, c.want)
		}
	}

	// A lock that can't be read is no lock of nothing.
	_, _, err := foundIn(t.Context(), nil, tree.Files{npmLockFile: "{"})
	if err == nil {
		t.Error("foundIn of a lock that is no JSON = nil, want an error")
	}
}
