// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
)

// acceptedOf gives a binary one entry per vulnerability, gathers a crate's IDs
// of a document into one entry, skips a statement of another status, and fails
// on a product of another package URL type.
func TestAcceptedOf(t *testing.T) {
	crate := crateKind.product(taplo)

	affected := statement(go9, binaryProduct(tool))
	affected.Status = openvex.StatusAffected

	docs := []vex.Document{{File: "a.json", Document: document(
		statement(go1, binaryProduct(tool), crate),
		statement(go2, crate),
		affected,
	)}}

	got, err := acceptedOf(docs)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 || got[0].Binary != tool || got[0].ID != go1 || got[0].File != "a.json" ||
		got[1].Crate != taplo || !slices.Equal(got[1].IDs, []string{go1, go2}) ||
		got[1].Reason != why {
		t.Errorf("acceptedOf = %+v", got)
	}

	docs[0].Statements = []openvex.Statement{statement(go1, "pkg:pypi/x")}
	if _, err = acceptedOf(docs); err == nil {
		t.Error("acceptedOf of a pkg:pypi product = nil, want an error")
	}
}

// productEntry reads a binary, a crate and a scoped npm package by their
// package URLs.
func TestProductEntry(t *testing.T) {
	for purl, want := range map[string]accepted{
		"pkg:generic/grype":         {Binary: "grype"},
		"pkg:cargo/taplo-cli":       {Crate: "taplo-cli"},
		"pkg:npm/%40scope/markdown": {Npm: "@scope/markdown"},
	} {
		if got, err := productEntry(purl); err != nil || got.Binary != want.Binary ||
			got.Crate != want.Crate || got.Npm != want.Npm {
			t.Errorf("productEntry(%q) = %+v, %v; want %+v", purl, got, err, want)
		}
	}

	if _, err := productEntry("grype"); err == nil {
		t.Error("productEntry of no package URL = nil, want an error")
	}
}
