// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex

import (
	"slices"
	"strings"
	"testing"

	openvex "github.com/openvex/go-vex/pkg/vex"
)

// govulncheck's unknown product becomes the given one, its author the given
// author, and every other field, a subcomponent's purl included, stays as written.
func TestWithProduct(t *testing.T) {
	const (
		doc = `{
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
		repo = "ghcr.io/org/fn"
	)

	out, err := WithProduct([]byte(doc), "pkg:oci/fn@x", repo)
	if err != nil {
		t.Fatal(err)
	}

	got, err := openvex.Parse(out)
	if err != nil {
		t.Fatal(err)
	}

	s := got.Statements[0]
	if got.Author != repo || got.ID != "govulncheck/vex:0123" ||
		s.Products[0].ID != "pkg:oci/fn@x" ||
		s.Products[0].Subcomponents[0].ID != "pkg:golang/golang.org/x/text@v0.3.5" ||
		s.Vulnerability.Name != "GO-2021-0113" ||
		s.Status != openvex.StatusNotAffected ||
		s.Justification != openvex.VulnerableCodeNotInExecutePath {
		t.Errorf("WithProduct =\n%s", out)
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

	out, err := WithProduct([]byte(doc), "pkg:oci/fn@x", "ghcr.io/org/fn")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(out), `"statements": []`) {
		t.Errorf("WithProduct =\n%s\nwant an empty statements array", out)
	}
}

func TestStatedIgnoresWhen(t *testing.T) {
	doc := func(id, when, status string) *openvex.VEX {
		v, err := openvex.Parse([]byte(`{"@context":"https://openvex.dev/ns/v0.2.0","@id":"` + id +
			`","author":"a","timestamp":"` + when + `","version":1,"statements":[` +
			`{"vulnerability":{"name":"GO-2026-0001"},"timestamp":"` + when + `",` +
			`"products":[{"@id":"p"}],"status":"` + status + `"` +
			func() string {
				if status == "not_affected" {
					return `,"justification":"vulnerable_code_not_in_execute_path"`
				}

				return ""
			}() + `}]}`))
		if err != nil {
			t.Fatal(err)
		}

		return v
	}
	older := doc("govulncheck/vex:1", "2026-12-01T00:00:00Z", "not_affected")
	newer := doc("govulncheck/vex:2", "2026-12-07T00:00:00Z", "not_affected")
	affected := doc("govulncheck/vex:3", "2026-12-07T00:00:00Z", "affected")

	a, err := stated(older)
	if err != nil {
		t.Fatal(err)
	}

	b, err := stated(newer)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(a, b) {
		t.Errorf("statements differing only in when and @id differ: %v, %v", a, b)
	}

	c, err := stated(affected)
	if err != nil {
		t.Fatal(err)
	}

	if slices.Equal(b, c) {
		t.Error("statements of another status are the same")
	}

	if !issuedAfter(newer, older) || issuedAfter(older, newer) {
		t.Error("issuedAfter does not order by timestamp")
	}

	if timeless := (&openvex.VEX{}); !issuedAfter(older, timeless) || issuedAfter(timeless, older) {
		t.Error("a document with no time is not the oldest")
	}
}

// The newest attested document decides: one stating the same, made earlier,
// is restated, and nothing attested restates nothing.
func TestRestates(t *testing.T) {
	doc := func(id, when, status string) string {
		return `{"@context":"https://openvex.dev/ns/v0.2.0","@id":"` + id +
			`","author":"a","timestamp":"` + when + `","version":1,"statements":[` +
			`{"vulnerability":{"name":"GO-2026-0001"},"products":[{"@id":"p"}],` +
			`"status":"` + status + `"}]}`
	}
	fresh := []byte(doc("govulncheck/vex:3", "2026-12-09T00:00:00Z", "affected"))
	stale := doc("govulncheck/vex:1", "2026-12-01T00:00:00Z", "fixed")
	same := doc("govulncheck/vex:2", "2026-12-07T00:00:00Z", "affected")

	for _, c := range []struct {
		attested []string
		want     bool
	}{
		{nil, false},
		{[]string{same, stale}, true},
		{[]string{stale}, false},
	} {
		got, err := Restates(c.attested, fresh)
		if err != nil {
			t.Fatal(err)
		}

		if got != c.want {
			t.Errorf("Restates(%d attested) = %v, want %v", len(c.attested), got, c.want)
		}
	}
}
