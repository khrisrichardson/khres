// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	openvex "github.com/openvex/go-vex/pkg/vex"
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
