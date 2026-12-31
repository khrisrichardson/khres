// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
)

// acceptedOf gives a binary one entry per vulnerability, gathers a crate's IDs
// of a document into one entry, skips a statement of another status, and fails
// on a product of another package URL type.
func TestAcceptedOf(t *testing.T) {
	const file = "a.json"

	crate := crateKind.product(taplo)

	affected := statement(go9, binaryProduct(tool))
	affected.Status = openvex.StatusAffected

	docs := []vex.Document{{File: file, Document: kept(
		statement(go1, binaryProduct(tool), crate),
		statement(go2, crate),
		affected,
	)}}

	got, err := acceptedOf(docs)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 || got[0].Binary != tool || got[0].ID != go1 || got[0].File != file ||
		got[1].Crate != taplo || !slices.Equal(got[1].IDs, []string{go1, go2}) ||
		got[1].Reason != why {
		t.Errorf("acceptedOf = %+v", got)
	}

	docs[0].Statements = []openvex.Statement{statement(go1, "pkg:pypi/x")}
	if _, err = acceptedOf(docs); err == nil {
		t.Error("acceptedOf of a pkg:pypi product = nil, want an error")
	}

	docs[0].Tooling = ""
	if got, err = acceptedOf(docs); err != nil || len(got) != 0 {
		t.Errorf("acceptedOf of another tool's pkg:pypi product = %+v, %v; want nothing", got, err)
	}
}

// What a document that isn't kept says of a product that nothing pins isn't judged, as a
// project's own release, and what it says of a pin is, as is all that a kept one says.
func TestAnswerable(t *testing.T) {
	const own = "our-server"

	statements := []openvex.Statement{
		statement(go1, binaryProduct(own)), statement(go2, binaryProduct(tool)),
		statement(rsec1, npmKind.product("@team/site")), statement(rsec2, npmKind.product(taplo)),
	}

	for name, tt := range map[string]struct {
		doc  *openvex.Document
		want []string
	}{
		"published": {document(statements...), []string{go2, rsec2}},
		"kept":      {kept(statements...), []string{go1, go2, rsec1, rsec2}},
	} {
		acc, err := acceptedOf([]vex.Document{{File: "a.json", Document: tt.doc}})
		if err != nil {
			t.Fatal(err)
		}

		locks := judgedLocks{owners: []string{taplo}}
		said := described(append(outlived(nil, answerable(aboutBinaries(acc), []string{tool})),
			locks.verdict(npmKind, acc, "")...))

		for _, id := range []string{go1, go2, rsec1, rsec2} {
			if want := slices.Contains(tt.want, id); said == nil ||
				strings.Contains(said.Error(), id) != want {
				t.Errorf("%s: judged %v; want %s in it: %t", name, said, id, want)
			}
		}
	}
}

// kept returns the document of statements that is the workspace's list of what it accepts.
func kept(statements ...openvex.Statement) *openvex.Document {
	doc := document(statements...)
	doc.Tooling = vex.KeptBy

	return doc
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
