// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex

import (
	"bytes"
	"fmt"
	"slices"

	openvex "github.com/openvex/go-vex/pkg/vex"
)

// WithAliases returns doc, an OpenVEX document, with each statement also naming its
// vulnerability by every ID of aliases that stands for it, and whether that added any.
// aliases has, for an ID, the others that its database relates to it. An ID stands for
// the vulnerability only when the statement names every one of those: one that it doesn't
// name may be another vulnerability, which the statement says nothing about.
//
// A scanner looks for a statement by the one ID it reports. The Go vulnerability database
// can name a vulnerability by its CVE for months before it names the GitHub advisory of the
// same one, and until then govulncheck's statement doesn't say that it is about both.
func WithAliases(doc []byte, aliases map[string][]string) (out []byte, added bool, err error) {
	v, err := openvex.Parse(doc)
	if err != nil {
		return nil, false, fmt.Errorf("parse the OpenVEX document: %w", err)
	}

	for i := range v.Statements {
		about := &v.Statements[i].Vulnerability
		// What it named before any was added, so that one ID never leads to the next.
		named := append([]openvex.VulnerabilityID{about.Name}, about.Aliases...)

		for id, others := range aliases {
			if len(others) == 0 || slices.Contains(named, openvex.VulnerabilityID(id)) ||
				slices.ContainsFunc(others, func(other string) bool {
					return !slices.Contains(named, openvex.VulnerabilityID(other))
				}) {
				continue
			}

			about.Aliases = append(about.Aliases, openvex.VulnerabilityID(id))
			added = true
		}

		slices.Sort(about.Aliases)
	}

	if !added {
		return doc, false, nil
	}

	var encoded bytes.Buffer
	if err := v.ToJSON(&encoded); err != nil {
		return nil, false, fmt.Errorf("encode the document: %w", err)
	}

	return encoded.Bytes(), true, nil
}
