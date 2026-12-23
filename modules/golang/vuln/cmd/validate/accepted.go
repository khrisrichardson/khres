// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/vuln-validate/internal/dagger"
)

// The package URL types an accepting statement names its product by: a
// binary by its file's name, as pkg:generic/<name>, a crate as
// pkg:cargo/<name>, and an npm tool by a package its lock installs at its
// root, as pkg:npm/<name>.
var (
	genericType = packageurl.TypeGeneric
	cargoType   = packageurl.TypeCargo
	npmType     = packageurl.TypeNPM
)

// accepted is a vulnerability accepted, and why: one a binary reaches, by
// Binary and ID, or those a crate's or npm tool's locked dependencies have, by
// Crate or Npm and IDs. File is the OpenVEX document that accepts it.
type accepted struct {
	Binary string   `json:"binary,omitempty"`
	ID     string   `json:"id,omitempty"`
	Crate  string   `json:"crate,omitempty"`
	Npm    string   `json:"npm,omitempty"`
	IDs    []string `json:"ids,omitempty"`
	Reason string   `json:"reason"`
	File   string   `json:"file"`
}

// Accepted returns the vulnerabilities the workspace's OpenVEX documents accept
// as a Markdown table, in the documents' order. It reads the committed
// documents in source, the workspace's files, never a scan, so the table
// changes only when they do.
func (*VulnValidate) Accepted(ctx context.Context, source *dagger.Directory) (string, error) {
	list, err := readAccepted(ctx, source)
	if err != nil {
		return "", err
	}

	return acceptedTable(list), nil
}

// readAccepted returns what the OpenVEX documents of src accept, as
// acceptedOf reads them. Binaries, Crates, Npm and Accepted all read the
// committed documents through it, so they agree on what is accepted.
func readAccepted(ctx context.Context, src *dagger.Directory) ([]accepted, error) {
	docs, err := vex.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	return acceptedOf(docs)
}

// acceptedOf returns what docs accept, in their order: one entry for each
// binary and vulnerability, and one for each crate or npm tool, with the IDs
// of every statement of a document that accepts some for it, and their
// reasons. A statement accepts a vulnerability for each product it names when
// its status is not_affected; its reason is its impact statement, or its
// justification when it has none. A statement of another status accepts
// nothing, and a product named other than by a package URL of the types above
// is an error, so a misspelled one fails rather than accepting nothing.
func acceptedOf(docs []vex.Document) ([]accepted, error) {
	var out []accepted

	locks := map[string]int{}

	for _, doc := range docs {
		for i := range doc.Statements {
			s := &doc.Statements[i]
			if s.Status != openvex.StatusNotAffected {
				continue
			}

			reason := s.ImpactStatement
			if reason == "" {
				reason = string(s.Justification)
			}

			id := string(s.Vulnerability.Name)

			for j := range s.Products {
				a, err := productEntry(s.Products[j].ID)
				if err != nil {
					return nil, fmt.Errorf("%s: statement of %s: %w", doc.File, id, err)
				}

				a.File, a.Reason = doc.File, reason
				if a.Binary != "" {
					a.ID = id
					out = append(out, a)

					continue
				}

				kind, owner := a.lockOwner()
				key := doc.File + " " + string(kind) + " " + owner

				at, ok := locks[key]
				if !ok {
					locks[key] = len(out)
					out = append(out, a)
					at = len(out) - 1
				}

				out[at].IDs = append(out[at].IDs, id)
				if !strings.Contains(out[at].Reason, reason) {
					out[at].Reason += "\n\n" + reason
				}
			}
		}
	}

	return out, nil
}

// productEntry returns an entry of the product whose package URL is purl,
// without its vulnerabilities or reason.
func productEntry(purl string) (accepted, error) {
	p, err := packageurl.FromString(purl)
	if err != nil {
		return accepted{}, fmt.Errorf("product %q: %w", purl, err)
	}

	name := p.Name
	if p.Namespace != "" {
		name = p.Namespace + "/" + p.Name
	}

	switch p.Type {
	case genericType:
		return accepted{Binary: name}, nil
	case cargoType:
		return accepted{Crate: name}, nil
	case npmType:
		return accepted{Npm: name}, nil
	}

	return accepted{}, fmt.Errorf("product %q is no pkg:%s, pkg:%s or pkg:%s package URL",
		purl, genericType, cargoType, npmType)
}

// binaryProduct returns the package URL an accepting statement names the
// binary name by.
func binaryProduct(name string) string {
	return packageurl.NewPackageURL(genericType, "", name, "", nil, "").ToString()
}

// acceptedTable renders accepted vulnerabilities as a Markdown table.
func acceptedTable(list []accepted) string {
	var b strings.Builder
	b.WriteString("| Pin | Vulnerabilities | Why they are accepted |\n| :--- | :--- | :--- |\n")

	for _, a := range list {
		reason := strings.Join(strings.Fields(a.Reason), " ")
		// A crate's or npm tool's IDs are folded in a <details> element that
		// counts them, as the workspace's long tables are, on one line, as a
		// table cell needs.
		if kind, owner := a.lockOwner(); kind != "" {
			ids := slices.Clone(a.IDs)
			slices.Sort(ids)

			links := make([]string, len(ids))
			for i, id := range ids {
				links[i] = fmt.Sprintf("[%s](https://osv.dev/vulnerability/%s)", id, id)
			}

			fmt.Fprintf(&b, "| %s `%s` | <details><summary>%d vulnerabilities</summary>"+
				"%s</details> | %s |\n", kind, owner, len(ids), strings.Join(links, " "), reason)

			continue
		}

		fmt.Fprintf(&b, "| binary `%s` | [%s](https://pkg.go.dev/vuln/%s) | %s |\n",
			a.Binary, a.ID, a.ID, reason)
	}

	if len(list) == 0 {
		b.WriteString("| none | | |\n")
	}

	return b.String()
}
