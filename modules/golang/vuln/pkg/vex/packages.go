// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	openvex "github.com/openvex/go-vex/pkg/vex"
	packageurl "github.com/package-url/packageurl-go"
)

// goModuleInformation is how syft starts the source it gives, in an SPDX SBOM, of a
// package it read from a Go binary, before the binary's path.
const goModuleInformation = "acquired package info from go module information: "

// AboutPackages returns doc, an OpenVEX document govulncheck wrote of the Go binary at
// binary in an image, with each statement made of the module it names, as sbom, the
// image's SPDX SBOM by syft, writes that module's Package URL. A scanner that reads the
// SBOM looks for a statement of the package it matched, by that text.
//
// A module is found by its path and version. A statement of one the SBOM lacks is left
// out, and so is one of a module that anything but binary put in the image, since
// govulncheck read no other copy of it.
//
// What it returns is true inside that image alone: another binary may reach what this
// one does not. So it is for a scan of the image, and is never to be published.
func AboutPackages(doc, sbom []byte, binary string) ([]byte, error) {
	v, err := openvex.Parse(doc)
	if err != nil {
		return nil, fmt.Errorf("parse govulncheck's OpenVEX: %w", err)
	}

	written, err := modulesOf(sbom, binary)
	if err != nil {
		return nil, err
	}

	statements := make([]openvex.Statement, 0, len(v.Statements))

	for i := range v.Statements {
		s := v.Statements[i]

		var products []openvex.Product

		for _, product := range s.Products {
			for _, module := range product.Subcomponents {
				if purl := written[moduleOf(module.ID)]; purl != "" {
					products = append(products, openvex.Product{ID: purl})
				}
			}
		}

		if len(products) > 0 {
			s.Products = products
			statements = append(statements, s)
		}
	}

	v.Statements = statements

	var out bytes.Buffer
	if err := v.ToJSON(&out); err != nil {
		return nil, fmt.Errorf("encode the document: %w", err)
	}

	return out.Bytes(), nil
}

// module is a Go module at a version, without the v that some writers of a Package URL
// leave off the standard library's.
type module struct{ path, version string }

// moduleOf returns the module purl names, or the zero module when it names none.
func moduleOf(purl string) module {
	p, err := packageurl.FromString(purl)
	if err != nil || p.Type != packageurl.TypeGolang || p.Version == "" {
		return module{}
	}

	return module{path.Join(p.Namespace, p.Name), strings.TrimPrefix(p.Version, "v")}
}

// modulesOf returns the Package URL sbom writes of each Go module that the binary at
// binary, and nothing else, put in the image.
func modulesOf(sbom []byte, binary string) (map[module]string, error) {
	var document struct {
		Packages []struct {
			SourceInfo   string `json:"sourceInfo"`
			ExternalRefs []struct {
				Locator string `json:"referenceLocator"`
			} `json:"externalRefs"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(sbom, &document); err != nil {
		return nil, fmt.Errorf("parse the image's SBOM: %w", err)
	}

	written, elsewhere := map[module]string{}, map[module]bool{}

	for _, p := range document.Packages {
		for _, ref := range p.ExternalRefs {
			m := moduleOf(ref.Locator)
			if m == (module{}) {
				continue
			}

			written[m] = ref.Locator
			elsewhere[m] = elsewhere[m] || p.SourceInfo != goModuleInformation+binary
		}
	}

	for m, is := range elsewhere {
		if is {
			delete(written, m)
		}
	}

	return written, nil
}
