// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// sample returns an OpenVEX document of one statement, of version 1.
func sample() *openvex.Document {
	at := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)

	return &openvex.Document{
		Context: openvex.Context, ID: "https://example.com/vex", Author: "a",
		Timestamp: &at, Version: 1,
		Statements: []openvex.Statement{{
			Vulnerability: openvex.Vulnerability{Name: "GO-1"},
			Products:      []openvex.Product{{ID: "pkg:generic/b"}},
			Status:        openvex.StatusNotAffected, ImpactStatement: "why",
		}},
	}
}

// maskStatements leaves the same text when only the statements, version and
// last_updated change, or the layout, and another text when any other field
// changes; it leaves a file that is no OpenVEX document as it is.
func TestMaskStatements(t *testing.T) {
	mask := func(doc *openvex.Document) string {
		t.Helper()

		contents, err := Encode(doc)
		if err != nil {
			t.Fatal(err)
		}

		masked, err := maskStatements(contents, nil)
		if err != nil {
			t.Fatal(err)
		}

		if len(masked.Values) != 2 {
			t.Errorf("maskStatements values = %+v, want statements and version", masked.Values)
		}

		return masked.Text
	}

	base := mask(sample())

	pruned := sample()
	pruned.Statements, pruned.Version = nil, 2
	now := time.Now()
	pruned.LastUpdated = &now

	contents, err := Encode(pruned)
	if err != nil {
		t.Fatal(err)
	}

	if masked, maskErr := maskStatements(contents, nil); maskErr != nil || masked.Text != base {
		t.Errorf("maskStatements of a pruned document = %q, %v; want %q", masked.Text, maskErr, base)
	}

	author := sample()
	author.Author = "b"

	if mask(author) == base {
		t.Error("maskStatements hides a change of author")
	}

	for _, other := range []string{"not json", `{"@context": "https://example.com"}`} {
		if masked, maskErr := maskStatements(other, nil); maskErr != nil || masked.Text != other {
			t.Errorf("maskStatements(%q) = %q, %v; want it as it is", other, masked.Text, maskErr)
		}
	}

	if !strings.HasPrefix(base, "{") {
		t.Errorf("maskStatements text = %q, want a JSON object", base)
	}
}

// A document whose path means another as a pattern is found, and the other,
// which is none, is not; Read reads it by its path.
func TestDocumentsNamedAsPatterns(t *testing.T) {
	const at = "vex/[slug].json"

	document, err := Encode(sample())
	if err != nil {
		t.Fatal(err)
	}

	source := tree.Files{at: document, "vex/s.json": "{}\n"}

	for _, documents := range []string{Documents, OptionalDocuments} {
		found, err := discovery.Discover(t.Context(), source, []string{documents})
		if err != nil {
			t.Fatal(err)
		}

		read, err := source.Matching(t.Context(), found[documents])
		if err != nil || !slices.Equal(read, []string{at}) {
			t.Errorf("%s finds %q, %v; want %s", documents, read, err, at)
		}
	}

	if docs, err := Read(t.Context(), source); err != nil || len(docs) != 1 || docs[0].File != at {
		t.Errorf("Read = %v, %v; want %s", docs, err, at)
	}
}

// The ranges are of the masked fields alone, each of its value as the file has it.
func TestFieldRanges(t *testing.T) {
	const contents = `{"author": "a", "version" : 12, "statements": [ {} ], "tooling": "b"}`

	ranges, err := fieldRanges(contents)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, r := range ranges {
		got[r.Name] = contents[r.From:r.To]
	}

	if want := map[string]string{"version": "12", "statements": "[ {} ]"}; !maps.Equal(got, want) {
		t.Errorf("fieldRanges = %q; want %q", got, want)
	}
}

// Only a document whose tooling is the whole of KeptBy is the generator's to prune.
func TestKept(t *testing.T) {
	for tooling, want := range map[string]bool{
		KeptBy: true, "": false, KeptBy + " and a person": false,
	} {
		document := sample()
		document.Tooling = tooling

		if d := (Document{Document: document}); d.Kept() != want {
			t.Errorf("Kept with the tooling %q = %t; want %t", tooling, d.Kept(), want)
		}
	}
}

// A field that the OpenVEX library doesn't know is named by its path, since Encode would
// leave it out, and one that holds nothing isn't. A document it knows whole has none.
func TestUnread(t *testing.T) {
	document := sample()

	contents, err := Encode(document)
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		old, with string
		want      []string
	}{
		"as Encode writes it": {"", "", nil},
		"a field":             {"{", `{"x-owner": {"team": 1},`, []string{"x-owner"}},
		"empty ones":          {"{", `{"x-a": "", "x-b": [], "x-c": {}, "x-d": null,`, nil},
		"one in a statement": {
			`"vulnerability"`, `"x-ticket": 1, "vulnerability"`, []string{"statements[0].x-ticket"},
		},
	} {
		d := Document{Document: document, Contents: strings.Replace(contents, c.old, c.with, 1)}
		if got, err := d.Unread(); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: Unread = %q, %v; want %q", name, got, err, c.want)
		}
	}

	if got := missing("a", []any{"b", "c"}, []any{"b"}); !slices.Equal(got, []string{"a[1]"}) {
		t.Errorf("missing of a list cut short = %q; want what was cut", got)
	}

	broken := Document{Document: document, Contents: "{"}
	if got, err := broken.Unread(); err == nil {
		t.Errorf("Unread of what is no JSON = %q; want an error", got)
	}
}
