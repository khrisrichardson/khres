// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package document finds the KRM documents of one apiVersion and kind,
// wherever the workspace keeps them, and owns the parts of one that a
// generator may claim: a field of the documents of that apiVersion and kind.
// It registers them with the engine's part registry, so the engine knows
// nothing of apiVersion or kind.
package document

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

//nolint:gochecknoinits // an owner registers its parts in init, as a database/sql driver does
func init() {
	declaration.RegisterPart(FieldOfKind)
}

// fieldOfKind is the kind of part FieldOfKind returns.
var fieldOfKind = &declaration.PartKind{Name: "FieldOfKind", Mask: maskFieldOfKind, Owns: "field"}

// FieldOfKind is the value of the field at keys in each YAML document whose
// apiVersion and kind are those given, such as the rules of a Talos
// ImageVerificationConfig. A document is found by its kind wherever the
// workspace keeps it, so an output may name every YAML file and own the field
// of that kind alone.
func FieldOfKind(apiVersion, kind string, keys ...string) declaration.Part {
	return fieldOfKind.Part(append([]string{apiVersion, kind}, keys...)...)
}

// documentSeparator is the line that separates the documents of a YAML file.
const documentSeparator = "---"

// maskFieldOfKind masks, as declaration.Field does, the value of the field at
// args[2:] in each YAML document whose apiVersion is args[0] and whose kind is
// args[1], and leaves every other document as it is. It splits contents into
// documents at each line that is only the document separator.
func maskFieldOfKind(contents string, args []string) (declaration.Masked, error) {
	if len(args) <= 2 {
		return declaration.Masked{}, errors.New("FieldOfKind names an apiVersion, a kind and a key")
	}

	field := declaration.Field(args[2:]...)

	var (
		out strings.Builder
		all declaration.Masked
		at  int
	)

	for _, doc := range documents(contents) {
		start := at
		at += len(doc)

		ok, err := ofKind(doc, args[0], args[1])
		if err != nil {
			return declaration.Masked{}, err
		}

		if !ok {
			out.WriteString(doc)

			continue
		}

		masked, err := field.Mask(doc)
		if err != nil {
			return declaration.Masked{}, err
		}

		out.WriteString(masked.Text)
		all.Values = append(all.Values, masked.Values...)

		for _, r := range masked.Ranges {
			r.From, r.To = start+r.From, start+r.To
			all.Ranges = append(all.Ranges, r)
		}
	}

	all.Text = out.String()

	return all, nil
}

// documents splits contents into its documents, each separator line kept at
// the start of the document it opens, so they join back into contents.
func documents(contents string) []string {
	var (
		docs    []string
		current strings.Builder
	)

	for line := range strings.Lines(contents) {
		if strings.TrimRight(line, "\r\n") == documentSeparator && current.Len() > 0 {
			docs = append(docs, current.String())
			current.Reset()
		}

		current.WriteString(line)
	}

	if current.Len() > 0 {
		docs = append(docs, current.String())
	}

	return docs
}

// ofKind reports whether doc, one YAML document, has the apiVersion and kind
// given.
func ofKind(doc, apiVersion, kind string) (bool, error) {
	var typed struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
	}

	if err := yaml.NewDecoder(strings.NewReader(doc)).Decode(&typed); err != nil {
		if errors.Is(err, io.EOF) {
			return false, nil
		}

		return false, fmt.Errorf("read a document's kind: %w", err)
	}

	return typed.APIVersion == apiVersion && typed.Kind == kind, nil
}
