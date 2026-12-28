// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex

import (
	"bytes"
	"fmt"

	openvex "github.com/openvex/go-vex/pkg/vex"
)

// UnknownProduct is the product govulncheck names in every statement it
// writes with -format openvex, since it reads a binary or a source tree, not
// whatever ships either.
const UnknownProduct = "Unknown Product"

// WithProduct returns doc, an OpenVEX document govulncheck wrote, with product
// as the product of every statement that names UnknownProduct, and author as
// its author, keeping every other field as govulncheck wrote it.
func WithProduct(doc []byte, product, author string) ([]byte, error) {
	v, err := openvex.Parse(doc)
	if err != nil {
		return nil, fmt.Errorf("parse govulncheck's OpenVEX: %w", err)
	}

	v.Author = author
	// A binary with no known vulnerability has no statements, which OpenVEX
	// writes as an empty array, never null.
	if v.Statements == nil {
		v.Statements = []openvex.Statement{}
	}

	for i := range v.Statements {
		for j := range v.Statements[i].Products {
			if p := &v.Statements[i].Products[j]; p.ID == UnknownProduct {
				p.ID = product
			}
		}
	}

	var out bytes.Buffer
	if err := v.ToJSON(&out); err != nil {
		return nil, fmt.Errorf("encode the document: %w", err)
	}

	return out.Bytes(), nil
}
