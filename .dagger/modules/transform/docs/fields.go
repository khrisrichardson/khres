// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
)

// crdGlob finds a pin transformer's CustomResourceDefinition, which
// controller-gen writes into its Transformer API package.
const crdGlob = "*_transformers.yaml"

// openAPISchema is the part of a CRD's OpenAPI v3 schema the fields table reads.
type openAPISchema struct {
	Description string                   `yaml:"description"`
	Type        string                   `yaml:"type"`
	Enum        []string                 `yaml:"enum"`
	Pattern     string                   `yaml:"pattern"`
	Properties  map[string]openAPISchema `yaml:"properties"`
	Items       *openAPISchema           `yaml:"items"`
	Required    []string                 `yaml:"required"`
}

// crdSchema is the part of a CustomResourceDefinition the fields table reads.
type crdSchema struct {
	Spec struct {
		Versions []struct {
			Schema struct {
				OpenAPIV3Schema openAPISchema `yaml:"openAPIV3Schema"`
			} `yaml:"schema"`
		} `yaml:"versions"`
	} `yaml:"spec"`
}

// fieldsHeader is the header of a fields table.
const fieldsHeader = "| Field | Type | Description |\n| :--- | :--- | :--- |\n"

// fieldsTable returns a Markdown table of the fields of the spec of the
// Transformer the project in dir defines, read from its CRD, which
// controller-gen writes from the Go types: each field's path, its type and
// its description, the field's doc comment. A row every pin transformer has,
// word for word, is in the shared fields table instead.
func (t *tables) fieldsTable(ctx context.Context, dir string) (string, error) {
	byRoot, err := t.fieldRows(ctx)
	if err != nil {
		return "", err
	}

	rows, ok := byRoot[dir]
	if !ok {
		return "", fmt.Errorf("a fields table belongs in a pin transformer's README, and %s is none", dir)
	}

	shared := sharedRows(byRoot)

	var b strings.Builder
	b.WriteString(fieldsHeader)

	for _, row := range rows {
		if !slices.Contains(shared, row) {
			b.WriteString(row)
		}
	}

	return b.String(), nil
}

// sharedFieldsTable returns a Markdown table of the rows of the spec every
// pin transformer has, word for word: the fields of the shared filter, policy
// and targets, as the first pin transformer orders them.
func (t *tables) sharedFieldsTable(ctx context.Context) (string, error) {
	byRoot, err := t.fieldRows(ctx)
	if err != nil {
		return "", err
	}

	shared := sharedRows(byRoot)
	if len(shared) == 0 {
		return "", errors.New("the pin transformers share no field")
	}

	return fieldsHeader + strings.Join(shared, ""), nil
}

// sharedRows returns the rows every one of byRoot's tables has, in the order
// of the table first by key.
func sharedRows(byRoot map[string][]string) []string {
	roots := slices.Sorted(maps.Keys(byRoot))
	if len(roots) == 0 {
		return nil
	}

	var shared []string

	for _, row := range byRoot[roots[0]] {
		missing := func(r string) bool { return !slices.Contains(byRoot[r], row) }
		if !slices.ContainsFunc(roots[1:], missing) {
			shared = append(shared, row)
		}
	}

	return shared
}

// fieldRows returns the rows of the fields table of every KRM function that serves a
// Transformer API, by its project's directory, read once. One is documented whether or
// not the workspace has a pin for it.
func (t *tables) fieldRows(ctx context.Context) (map[string][]string, error) {
	return t.fields.get(func() (map[string][]string, error) {
		functions, err := t.krmFunctions(ctx)
		if err != nil {
			return nil, err
		}

		byRoot := make(map[string][]string, len(functions))
		for i := range functions {
			f := &functions[i]
			if f.api == "" {
				continue
			}

			crds, err := t.source.Glob(ctx, path.Join(f.api, crdGlob))
			if err != nil {
				return nil, err
			}

			if len(crds) != 1 {
				return nil, fmt.Errorf("a fields table needs one CRD in %s, not %d", f.api, len(crds))
			}

			contents, err := t.source.Contents(ctx, crds[0])
			if err != nil {
				return nil, err
			}

			if byRoot[f.root], err = specFields(contents); err != nil {
				return nil, fmt.Errorf("%s: %w", crds[0], err)
			}
		}

		return byRoot, nil
	})
}

// specFields returns the rows of the fields table of the CRD contents, one
// line each.
func specFields(contents string) ([]string, error) {
	var crd crdSchema
	if err := yaml.Unmarshal([]byte(contents), &crd); err != nil {
		return nil, fmt.Errorf("read the CRD: %w", err)
	}

	if len(crd.Spec.Versions) != 1 {
		return nil, errors.New("a fields table needs a CRD of one version")
	}

	spec, ok := crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"]
	if !ok {
		return nil, errors.New("the CRD has no spec")
	}

	var b strings.Builder
	if err := writeFields(&b, "spec", &spec); err != nil {
		return nil, err
	}

	return slices.Collect(strings.Lines(b.String())), nil
}

// writeFields writes a row for each field of s, the schema at the path p,
// and of the fields under it, by name. A list of objects is followed by the
// fields of each of its items, under p[].
func writeFields(b *strings.Builder, p string, s *openAPISchema) error {
	if s.Items != nil {
		s = s.Items
		p += "[]"
	}

	names := make([]string, 0, len(s.Properties))
	for name := range s.Properties {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		field := s.Properties[name]

		at := p + "." + name
		if field.Description == "" {
			return fmt.Errorf("%s has no description: document its Go field", at)
		}

		fmt.Fprintf(b, "| `%s` | %s | %s |\n", at,
			fieldType(&field, slices.Contains(s.Required, name)),
			mdtable.Cell(strings.Join(strings.Fields(field.Description), " ")))

		if err := writeFields(b, at, &field); err != nil {
			return err
		}
	}

	return nil
}

// fieldType returns what a field of schema s holds, as a table cell.
func fieldType(s *openAPISchema, required bool) string {
	what := s.Type
	switch {
	case s.Items != nil:
		what = "list of " + s.Items.Type + "s"
	case len(s.Enum) > 0:
		quoted := make([]string, len(s.Enum))
		for i, e := range s.Enum {
			quoted[i] = "`" + e + "`"
		}

		what = quoted[len(quoted)-1]
		if len(quoted) > 1 {
			what = strings.Join(quoted[:len(quoted)-1], ", ") + " or " + what
		}
	case s.Pattern != "":
		what += " matching `" + s.Pattern + "`"
	}

	if required {
		what += ", required"
	}

	return mdtable.Cell(what)
}
