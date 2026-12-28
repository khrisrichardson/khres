// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
)

// What the tests' binary is built with, as syft writes each, and where it is.
const (
	textPURL   = "pkg:golang/golang.org/x/text@v0.3.5"
	stdlibPURL = "pkg:golang/stdlib@1.26.2"
	function   = "/usr/local/bin/fn"
)

// stating returns an OpenVEX document as govulncheck writes one, with a not_affected
// statement of the module each purl names.
func stating(purls ...string) string {
	statements := make([]string, len(purls))
	for i, purl := range purls {
		statements[i] = fmt.Sprintf(`{"vulnerability": {"name": "GO-%d", "aliases": ["GHSA-%d"]},
			"products": [{"@id": "Unknown Product", "subcomponents": [{"@id": %q}]}],
			"status": "not_affected", "justification": "vulnerable_code_not_in_execute_path"}`,
			i, i, purl)
	}

	return `{"@context": "https://openvex.dev/ns/v0.2.0", "@id": "govulncheck/vex:0", ` +
		`"author": "Unknown Author", "version": 1, "statements": [` +
		strings.Join(statements, ",") + `]}`
}

// listing returns an SPDX SBOM as syft writes one, of a package for each purl, from the
// Go binary or other place each names after a space.
func listing(packages ...string) string {
	entries := make([]string, len(packages))
	for i, p := range packages {
		purl, from, _ := strings.Cut(p, " ")
		entries[i] = fmt.Sprintf(`{"sourceInfo": %q, "externalRefs": [
			{"referenceType": "cpe23Type", "referenceLocator": "cpe:2.3:a:x"},
			{"referenceType": "purl", "referenceLocator": %q}]}`, from, purl)
	}

	return `{"packages": [` + strings.Join(entries, ",") + `]}`
}

// in returns the source syft gives of a package it read from the Go binary at path.
func in(path string) string {
	return " acquired package info from go module information: " + path
}

// TestAboutPackages checks which statements are kept, and of what: each of a module the
// binary alone put in the image, by the Package URL the SBOM writes.
func TestAboutPackages(t *testing.T) {
	const theirs = "pkg:golang/golang.org%2Fx%2Ftext@v0.3.5"

	for name, tc := range map[string]struct {
		doc, sbom string
		want      []string
	}{
		"the SBOM's spelling": {
			stating(theirs, "pkg:golang/stdlib@v1.26.2"),
			listing(textPURL+in(function), stdlibPURL+in(function)),
			[]string{textPURL, stdlibPURL},
		},
		"another version": {
			stating(theirs), listing("pkg:golang/golang.org/x/text@v0.3.6" + in(function)), nil,
		},
		"another module": {
			stating(theirs), listing("pkg:golang/golang.org/x/net@v0.3.5" + in(function)), nil,
		},
		"no Go module": {
			stating(theirs), listing("pkg:generic/golang.org/x/text@v0.3.5" + in(function)), nil,
		},
		"no version": {
			stating("pkg:golang/example.com/m"), listing("pkg:golang/example.com/m" + in(function)), nil,
		},
		"another binary": {
			stating(theirs), listing(textPURL + in("/usr/bin/other")), nil,
		},
		"another binary's copy too": {
			stating(theirs),
			listing(textPURL+in(function), textPURL+in("/usr/bin/other"), textPURL+in(function)), nil,
		},
		"another source": {stating(theirs), listing(textPURL + " from " + function), nil},
		"no module named": {
			stating("Unknown"), listing("Unknown"+in(function), textPURL+in(function)), nil,
		},
		"no statement": {stating(), listing(textPURL + in(function)), nil},
	} {
		out, err := vex.AboutPackages([]byte(tc.doc), []byte(tc.sbom), function)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		v, err := openvex.Parse(out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		var got []string

		for i := range v.Statements {
			s := &v.Statements[i]
			if len(s.Products) == 0 {
				t.Errorf("%s: a statement is of nothing: %+v", name, s)
			}

			for _, p := range s.Products {
				got = append(got, p.ID)
			}

			if s.Status != openvex.StatusNotAffected || len(s.Vulnerability.Aliases) != 1 {
				t.Errorf("%s: a statement lost what it says: %+v", name, s)
			}
		}

		if !slices.Equal(got, tc.want) || !strings.Contains(string(out), `"statements": [`) {
			t.Errorf("%s: the statements are of %q, want %q:\n%s", name, got, tc.want, out)
		}
	}
}

// TestAboutPackagesFails checks that what is no OpenVEX or no SBOM gives no document.
func TestAboutPackagesFails(t *testing.T) {
	for doc, sbom := range map[string]string{"": listing(), stating(): "SPDXVersion: 2.3"} {
		if out, err := vex.AboutPackages([]byte(doc), []byte(sbom), function); err == nil {
			t.Errorf("AboutPackages(%q, %q) = %s, want an error", doc, sbom, out)
		}
	}
}
