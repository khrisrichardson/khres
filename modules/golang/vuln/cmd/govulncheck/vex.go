// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/openvex/go-vex/pkg/vex"

	"dagger.io/dagger/core"

	"dagger/govulncheck/internal/dagger"
)

// unknownProduct is the product govulncheck names in every statement it writes,
// since it reads a binary or a source tree, not whatever ships either.
const unknownProduct = "Unknown Product"

// Openvex returns an OpenVEX document of binary, a Go executable, as product
// ships it: govulncheck's statement of whether each known vulnerability of a
// module the binary includes is reachable in it. A vulnerability whose code the
// binary includes but never calls is not_affected,
// vulnerable_code_not_in_execute_path, which a scanner that reads only an
// SBOM's versions cannot tell. govulncheck reads the binary itself and names
// its product as unknown, so each statement names product instead, and the
// document names author as the one who makes the statements.
func (m *Govulncheck) Openvex(
	ctx context.Context,
	// The Go executable.
	binary *dagger.File,
	// What ships the binary, by a package URL or another IRI, such as
	// pkg:oci/fn@sha256:...?repository_url=ghcr.io/org/fn.
	product string,
	// Who makes the statements, such as the repository that publishes product.
	author string,
) (*dagger.File, error) {
	const (
		bin = "/binary"
		// mode is how govulncheck scans a compiled executable.
		mode = "binary"
	)

	out, err := m.Ctr.
		WithMountedFile(bin, binary).
		WithExec([]string{"-mode", mode, "-format", "openvex", bin},
			dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("govulncheck: %w", err)
	}

	doc, err := withProduct([]byte(out), product, author)
	if err != nil {
		return nil, err
	}

	return core.NewDirectory().WithNewFile("vex.json", string(doc)).File("vex.json"), nil
}

// Restates reports whether the newest of attested, OpenVEX documents as an
// image's attestations hold them, states what fresh does: the same statements,
// whenever and in whichever document each was made. So a publisher attests an
// image's VEX again only when what it states changes, as when a newly known
// vulnerability reaches the binary, and not because the time did.
func (*Govulncheck) Restates(
	ctx context.Context,
	// OpenVEX documents, each as JSON, such as an image's attestations' predicates.
	attested []string,
	// The OpenVEX document as it would be attested now.
	fresh *dagger.File,
) (bool, error) {
	contents, err := fresh.Contents(ctx)
	if err != nil {
		return false, err
	}

	now, err := vex.Parse([]byte(contents))
	if err != nil {
		return false, fmt.Errorf("parse the fresh OpenVEX: %w", err)
	}

	var newest *vex.VEX

	for _, a := range attested {
		v, perr := vex.Parse([]byte(a))
		if perr != nil {
			return false, fmt.Errorf("parse an attested OpenVEX: %w", perr)
		}

		if newest == nil || issuedAfter(v, newest) {
			newest = v
		}
	}

	if newest == nil {
		return false, nil
	}

	was, err := stated(newest)
	if err != nil {
		return false, err
	}

	is, err := stated(now)
	if err != nil {
		return false, err
	}

	return slices.Equal(was, is), nil
}

// issuedAfter reports whether a was issued after b, a document with no time
// counting as the oldest.
func issuedAfter(a, b *vex.VEX) bool {
	switch {
	case a.Timestamp == nil:
		return false
	case b.Timestamp == nil:
		return true
	}

	return a.Timestamp.After(*b.Timestamp)
}

// stated returns each statement of v as JSON, sorted, without the fields that
// name when or as what it was made: its @id and its times.
func stated(v *vex.VEX) ([]string, error) {
	out := make([]string, 0, len(v.Statements))
	for i := range v.Statements {
		st := v.Statements[i]
		st.ID = ""
		st.Timestamp, st.LastUpdated, st.ActionStatementTimestamp = nil, nil, nil

		b, err := json.Marshal(st)
		if err != nil {
			return nil, err
		}

		out = append(out, string(b))
	}

	slices.Sort(out)

	return out, nil
}

// withProduct returns the OpenVEX document doc with product as the product of
// every statement that names govulncheck's unknown one, and author as its
// author, keeping every other field as govulncheck wrote it.
func withProduct(doc []byte, product, author string) ([]byte, error) {
	v, err := vex.Parse(doc)
	if err != nil {
		return nil, fmt.Errorf("parse govulncheck's OpenVEX: %w", err)
	}

	v.Author = author
	// A binary with no known vulnerability has no statements, which OpenVEX
	// writes as an empty array, never null.
	if v.Statements == nil {
		v.Statements = []vex.Statement{}
	}

	for i := range v.Statements {
		for j := range v.Statements[i].Products {
			if p := &v.Statements[i].Products[j]; p.ID == unknownProduct {
				p.ID = product
			}
		}
	}

	var out bytes.Buffer
	if err := v.ToJSON(&out); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}
