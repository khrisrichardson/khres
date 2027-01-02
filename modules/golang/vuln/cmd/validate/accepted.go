// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"net/url"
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
// Crate or Npm and IDs. Version is the one version of it that is accepted, or "" for
// every one. File is the OpenVEX document that accepts it, and Kept
// whether that one is the workspace's list of what it accepts, as vex.Document's
// Kept says.
type accepted struct {
	Binary  string   `json:"binary,omitempty"`
	ID      string   `json:"id,omitempty"`
	Crate   string   `json:"crate,omitempty"`
	Npm     string   `json:"npm,omitempty"`
	Version string   `json:"version,omitempty"`
	IDs     []string `json:"ids,omitempty"`
	Reason  string   `json:"reason"`
	File    string   `json:"file"`
	Kept    bool     `json:"kept,omitempty"`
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
// justification when it has none. A product with a version is accepted at that
// version alone. A statement of another status accepts nothing. In a document
// that is kept, a product named other than by a package URL of the types above
// is an error, so a misspelled one fails. In any other, such as one that a
// project publishes about its own image, it is passed over, and so is one of no
// version: whoever wrote it did not see every version that the workspace may
// pin, nor every project whose file has that name.
func acceptedOf(docs []vex.Document) ([]accepted, error) {
	all := acceptances{locks: map[string]int{}}

	for d := range docs {
		doc := &docs[d]

		for i := range doc.Statements {
			s := &doc.Statements[i]
			if s.Status != openvex.StatusNotAffected {
				continue
			}

			if err := all.add(doc, s); err != nil {
				return nil, err
			}
		}
	}

	return all.entries, nil
}

// acceptances gathers what the statements of documents accept.
type acceptances struct {
	entries []accepted
	// locks has the place among entries of each crate and npm tool of a document.
	locks map[string]int
}

// add adds what s, a statement of doc that accepts a vulnerability, says of each product.
func (c *acceptances) add(doc *vex.Document, s *openvex.Statement) error {
	reason := s.ImpactStatement
	if reason == "" {
		reason = string(s.Justification)
	}

	id := string(s.Vulnerability.Name)

	for i := range s.Products {
		a, err := productEntry(s.Products[i].ID)
		if !doc.Kept() && (err != nil || a.Version == "") {
			continue
		}

		if err != nil {
			return fmt.Errorf("%s: statement of %s: %w", doc.File, id, err)
		}

		a.File, a.Reason, a.Kept = doc.File, reason, doc.Kept()
		if a.Binary != "" {
			a.ID = id
			c.entries = append(c.entries, a)

			continue
		}

		kind, owner := a.lockOwner()
		key := strings.Join([]string{doc.File, string(kind), owner, a.Version}, " ")

		at, ok := c.locks[key]
		if !ok {
			at = len(c.entries)
			c.locks[key] = at
			c.entries = append(c.entries, a)
		}

		entry := &c.entries[at]

		entry.IDs = append(entry.IDs, id)
		if !strings.Contains(entry.Reason, reason) {
			entry.Reason += "\n\n" + reason
		}
	}

	return nil
}

// answerable returns those of acc that a check holds to what it finds: each of a document that is
// kept. What any other says is of one version of a product, which nothing here may pin, or not
// any more, and that is no fault of the document.
func answerable(acc []accepted) []accepted {
	return slices.DeleteFunc(slices.Clone(acc), func(a accepted) bool { return !a.Kept })
}

// name returns the name of a's product, without its version.
func (a *accepted) name() string { return a.Binary + a.Crate + a.Npm }

// titled returns the name of a's product, with its version when it accepts for that one alone.
func (a *accepted) titled() string {
	if a.Version == "" {
		return a.name()
	}

	return a.name() + " " + a.Version
}

// at reports whether a accepts for its product at one of versions, the ways to write the
// version pinned: for every one when it names none, and otherwise for the one it names, whose
// v some leave out.
func (a *accepted) at(versions ...string) bool {
	return a.Version == "" || slices.ContainsFunc(versions, func(v string) bool {
		return strings.TrimPrefix(v, "v") == strings.TrimPrefix(a.Version, "v")
	})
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
		return accepted{Binary: name, Version: p.Version}, nil
	case cargoType:
		return accepted{Crate: name, Version: p.Version}, nil
	case npmType:
		return accepted{Npm: name, Version: p.Version}, nil
	}

	return accepted{}, fmt.Errorf("product %q is no pkg:%s, pkg:%s or pkg:%s package URL",
		purl, genericType, cargoType, npmType)
}

// binaryProduct returns the package URL an accepting statement names the
// binary name by.
func binaryProduct(name string) string {
	return packageurl.NewPackageURL(genericType, "", name, "", nil, "").ToString()
}

// acceptable says how a statement names product, a package URL without a version, to accept
// what one of versions has, the ones pinned: at each, which any OpenVEX document may say. Where
// none is known it takes the list that is kept, the one that accepts for every version.
func acceptable(product string, versions ...string) string {
	var out []string

	for _, v := range versions {
		// PathEscape leaves an @, which would end the name there, as in the tag @scope/tool@1.2.3.
		said := product + "@" + strings.ReplaceAll(url.PathEscape(v), "@", "%40")
		if v != "" && !slices.Contains(out, said) {
			out = append(out, said)
		}
	}

	if len(out) == 0 {
		return product + ", in a document whose tooling is " + vex.KeptBy + ","
	}

	return strings.Join(out, " and ")
}

// acceptedTable renders accepted vulnerabilities as a Markdown table.
func acceptedTable(list []accepted) string {
	var b strings.Builder
	b.WriteString("| Pin | Vulnerabilities | Why they are accepted |\n| :--- | :--- | :--- |\n")

	for i := range list {
		a := &list[i]

		reason := strings.Join(strings.Fields(a.Reason), " ")
		// A crate's or npm tool's IDs are folded in a <details> element that
		// counts them, as the workspace's long tables are, on one line, as a
		// table cell needs.
		if kind, _ := a.lockOwner(); kind != "" {
			ids := slices.Clone(a.IDs)
			slices.Sort(ids)

			links := make([]string, len(ids))
			for i, id := range ids {
				links[i] = fmt.Sprintf("[%s](https://osv.dev/vulnerability/%s)", id, id)
			}

			fmt.Fprintf(&b, "| %s `%s` | <details><summary>%d vulnerabilities</summary>"+
				"%s</details> | %s |\n", kind, a.titled(), len(ids), strings.Join(links, " "), reason)

			continue
		}

		fmt.Fprintf(&b, "| binary `%s` | [%s](https://pkg.go.dev/vuln/%s) | %s |\n",
			a.titled(), a.ID, a.ID, reason)
	}

	if len(list) == 0 {
		b.WriteString("| none | | |\n")
	}

	return b.String()
}
