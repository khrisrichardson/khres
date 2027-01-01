// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package vex finds a workspace's OpenVEX documents by their JSON-LD context,
// wherever the workspace keeps them, and reads and writes them with the
// OpenVEX project's own Go library. It registers them with the engine's
// discovery, as a stand-in a declaration reads, and the part of them a
// generator may claim, their statements, so the engine knows nothing of
// OpenVEX. It reads too what govulncheck writes with -format openvex:
// WithProduct names what ships the binary in it, and Restates tells whether
// an attested document already states the same.
package vex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Documents stands, among the patterns a declaration.Files reads, for the
// workspace's OpenVEX documents: each JSON file whose JSON-LD @context is
// OpenVEX's, wherever the workspace keeps it.
const Documents = "openvex:documents"

// OptionalDocuments stands for the same documents in a declaration of what
// only consults them, as a check that lets one accept what it finds: a
// workspace that accepts nothing has none, and the check still has its own
// files to examine. What examines the documents themselves reads Documents.
const OptionalDocuments = "openvex:optional-documents"

// jsonFiles are the files an OpenVEX document may be: JSON, which the
// specification writes it in.
var jsonFiles = []string{"**/*.json"}

// contextLine matches the line of a JSON file that gives OpenVEX's @context,
// of any version of the specification.
var contextLine = `"@context"\s*:\s*"` + regexp.QuoteMeta(openvex.Context)

//nolint:gochecknoinits // an owner registers its stand-in and parts in init
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Documents,
		From:     jsonFiles,
		Find:     patterns,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: OptionalDocuments,
		From:     jsonFiles,
		Find:     patterns,
		Optional: true,
	})
	declaration.RegisterPart(Statements)
}

// patterns returns the pattern of each file Find returns.
func patterns(ctx context.Context, source tree.Tree) ([]string, error) {
	files, err := Find(ctx, source)

	return tree.EachExactly(files), err
}

// Find returns the OpenVEX documents of source, sorted: each JSON file with a
// line that gives OpenVEX's @context.
func Find(ctx context.Context, source tree.Tree) ([]string, error) {
	matches, err := source.Search(ctx, contextLine, jsonFiles)
	if err != nil {
		return nil, err
	}

	files := make([]string, 0, len(matches))
	for _, m := range matches {
		files = append(files, m.File)
	}

	slices.Sort(files)

	return slices.Compact(files), nil
}

// A Document is an OpenVEX document of the workspace, and the file that holds
// it.
type Document struct {
	*openvex.Document

	File string
	// Contents is what the file holds.
	Contents string
}

// KeptBy is the whole of what the tooling field of a document holds, the one the specification
// has for how a document is made, to have what no longer holds dropped from it: the generator
// that drops it.
const KeptBy = "vuln-transform/accepted"

// Kept reports whether d's tooling is KeptBy. Any other document is a person's or another
// tool's alone, such as one published with a release, whose products no pin names.
func (d *Document) Kept() bool { return d.Tooling == KeptBy }

// Unread returns the fields of d's file that the OpenVEX library doesn't know, sorted, each by its
// path, as statements[0].x-ticket. Encode would leave them out.
func (d *Document) Unread() ([]string, error) {
	encoded, err := Encode(d.Document)
	if err != nil {
		return nil, err
	}

	var written, read any
	if err := json.Unmarshal([]byte(d.Contents), &written); err != nil {
		return nil, fmt.Errorf("read the document: %w", err)
	}

	if err := json.Unmarshal([]byte(encoded), &read); err != nil {
		return nil, fmt.Errorf("read the document again: %w", err)
	}

	return missing("", written, read), nil
}

// missing returns the path of each field that written, a JSON value at path, has and read, the
// same value read and written again, doesn't, sorted. An empty one is no loss.
func missing(path string, written, read any) []string {
	var lost []string

	switch w := written.(type) {
	case map[string]any:
		r, _ := read.(map[string]any)

		for _, name := range slices.Sorted(maps.Keys(w)) {
			at := strings.TrimPrefix(path+"."+name, ".")

			if value, ok := r[name]; ok {
				lost = append(lost, missing(at, w[name], value)...)
			} else if !slices.Contains([]string{`""`, "[]", "{}", "null"}, compact(w[name])) {
				lost = append(lost, at)
			}
		}
	case []any:
		r, _ := read.([]any)

		for i := range w {
			at := fmt.Sprintf("%s[%d]", path, i)

			if i < len(r) {
				lost = append(lost, missing(at, w[i], r[i])...)
			} else {
				lost = append(lost, at)
			}
		}
	}

	return lost
}

// compact returns value as JSON.
func compact(value any) string {
	contents, err := json.Marshal(value)
	if err != nil {
		return ""
	}

	return string(contents)
}

// Read returns the OpenVEX documents of source, as Find finds them, parsed.
// It fails on a file that gives OpenVEX's @context but is no OpenVEX
// document, naming the file.
func Read(ctx context.Context, source tree.Tree) ([]Document, error) {
	files, err := Find(ctx, source)
	if err != nil {
		return nil, err
	}

	docs := make([]Document, 0, len(files))

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		doc, err := openvex.Parse([]byte(contents))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if !isOpenVEX(doc.Context) {
			return nil, fmt.Errorf("%s: @context %q is not OpenVEX's", file, doc.Context)
		}

		docs = append(docs, Document{File: file, Contents: contents, Document: doc})
	}

	return docs, nil
}

// Encode returns doc as the OpenVEX library writes it: indented JSON.
func Encode(doc *openvex.Document) (string, error) {
	var b bytes.Buffer
	if err := doc.ToJSON(&b); err != nil {
		return "", fmt.Errorf("encode the document: %w", err)
	}

	return b.String(), nil
}

// isOpenVEX reports whether locator, a document's @context, is OpenVEX's, of
// any version.
func isOpenVEX(locator string) bool {
	return strings.HasPrefix(locator, openvex.Context)
}

// statementsKind is the kind of part Statements returns.
var statementsKind = &declaration.PartKind{
	Name: "Statements", Mask: maskStatements, Owns: "OpenVEX statements",
}

// documentFields are the fields of an OpenVEX document that its statements
// part holds: the statements, and the version and last_updated that the
// specification moves with every change to them.
var documentFields = []string{"statements", "version", "last_updated"}

// Statements is the statements of each OpenVEX document, with the version and
// last_updated that move with them, wherever the workspace keeps it. A
// document is found by its @context, so an output may name every JSON file and
// own the statements of the OpenVEX documents alone.
func Statements() declaration.Part {
	return statementsKind.Part()
}

// maskStatements masks each field of documentFields in contents when it is an
// OpenVEX document: the text left is the document's other fields, as sorted
// compact JSON, so a change to the fields it holds, or to how the file is laid
// out, leaves it as it was, and a change to any other field does not. Any
// other file is left as it is.
func maskStatements(contents string, _ []string) (declaration.Masked, error) {
	var fields map[string]json.RawMessage

	err := json.Unmarshal([]byte(contents), &fields)
	if err != nil {
		// A file that is no JSON object is no OpenVEX document.
		return declaration.Masked{Text: contents}, nil //nolint:nilerr // left as it is
	}

	var locator string
	if err = json.Unmarshal(fields["@context"], &locator); err != nil || !isOpenVEX(locator) {
		return declaration.Masked{Text: contents}, nil //nolint:nilerr // no OpenVEX document
	}

	var masked declaration.Masked

	for _, field := range documentFields {
		value, ok := fields[field]
		if !ok {
			continue
		}

		var b bytes.Buffer
		if compactErr := json.Compact(&b, value); compactErr != nil {
			return declaration.Masked{}, fmt.Errorf("read %s: %w", field, compactErr)
		}

		masked.Values = append(masked.Values, declaration.Value{Name: field, Content: b.String()})
		delete(fields, field)
	}

	text, err := json.Marshal(fields)
	if err != nil {
		return declaration.Masked{}, fmt.Errorf("encode the other fields: %w", err)
	}

	// The fields it holds are left out, not replaced by Owned, so a
	// last_updated that comes or goes leaves the text as it was.
	masked.Text = string(text)
	masked.Ranges, err = fieldRanges(contents)

	return masked, err
}

// fieldRanges returns where in contents, a JSON object, the value of each of
// documentFields is.
func fieldRanges(contents string) ([]declaration.Range, error) {
	dec := json.NewDecoder(strings.NewReader(contents))
	// The brace that opens the object.
	if _, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("read the document: %w", err)
	}

	var ranges []declaration.Range

	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("read a field's name: %w", err)
		}

		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("read %v: %w", key, err)
		}

		if name, ok := key.(string); ok && slices.Contains(documentFields, name) {
			end := int(dec.InputOffset())
			ranges = append(ranges, declaration.Range{Name: name, From: end - len(value), To: end})
		}
	}

	return ranges, nil
}
