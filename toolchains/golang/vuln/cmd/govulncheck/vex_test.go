// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/openvex/go-vex/pkg/vex"
)

// govulncheck's unknown product becomes the given one, its author the given
// author, and every other field, a subcomponent's purl included, stays as written.
func TestWithProduct(t *testing.T) {
	const doc = `{
  "@context": "https://openvex.dev/ns/v0.2.0",
  "@id": "govulncheck/vex:0123",
  "author": "Unknown Author",
  "timestamp": "2026-12-02T00:00:00Z",
  "version": 1,
  "statements": [{
    "vulnerability": {"@id": "https://pkg.go.dev/vuln/GO-2021-0113", "name": "GO-2021-0113"},
    "products": [{
      "@id": "Unknown Product",
      "subcomponents": [{"@id": "pkg:golang/golang.org/x/text@v0.3.5"}]
    }],
    "status": "not_affected",
    "justification": "vulnerable_code_not_in_execute_path"
  }]
}`
	const repo = "ghcr.io/org/fn"
	out, err := withProduct([]byte(doc), "pkg:oci/fn@x", repo)
	if err != nil {
		t.Fatal(err)
	}
	got, err := vex.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	s := got.Statements[0]
	if got.Author != repo || got.ID != "govulncheck/vex:0123" ||
		s.Products[0].ID != "pkg:oci/fn@x" ||
		s.Products[0].Subcomponents[0].ID != "pkg:golang/golang.org/x/text@v0.3.5" ||
		s.Vulnerability.Name != "GO-2021-0113" ||
		s.Status != vex.StatusNotAffected ||
		s.Justification != vex.VulnerableCodeNotInExecutePath {
		t.Errorf("withProduct =\n%s", out)
	}
}

// A binary with no known vulnerability keeps an empty statements array, as
// OpenVEX requires, rather than null.
func TestWithProductNoStatements(t *testing.T) {
	const doc = `{
  "@context": "https://openvex.dev/ns/v0.2.0",
  "author": "Unknown Author",
  "statements": []
}`
	out, err := withProduct([]byte(doc), "pkg:oci/fn@x", "ghcr.io/org/fn")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"statements": []`) {
		t.Errorf("withProduct =\n%s\nwant an empty statements array", out)
	}
}
