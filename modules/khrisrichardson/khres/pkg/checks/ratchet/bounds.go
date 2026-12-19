// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ratchet

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// header opens a bounds file, so whoever reads it knows not to edit it.
const header = "# The most each ratchet's count may be. Tighten writes this file and only\n" +
	"# ever lowers a bound; edit the counters, never this file.\n"

// intTag is the YAML tag of a whole number, the only value a bound may be.
const intTag = "!!int"

// Read returns the bounds a bounds file holds: a YAML mapping of each
// ratchet's name to its bound. A bound that is not a whole number of zero or
// more, an empty name, a name that is not written out, such as an alias, a
// name given twice, or a second YAML document is an error, since a bound read
// wrong would let a count rise unseen.
func Read(contents string) (Bounds, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))

	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read bounds: %w", err)
	}

	var next yaml.Node
	if err := dec.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read bounds: line %d: want one YAML document", next.Line)
	}

	bounds := Bounds{}
	if len(doc.Content) == 0 {
		return bounds, nil
	}

	mapping := doc.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("read bounds: line %d: want a mapping of ratchet to bound", mapping.Line)
	}

	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key, value := mapping.Content[i], mapping.Content[i+1]

		var bound int
		if key.Kind != yaml.ScalarNode || key.Value == "" || value.ShortTag() != intTag ||
			value.Decode(&bound) != nil || bound < 0 {
			return nil, fmt.Errorf("read bounds: line %d: %q is not a ratchet and a bound of 0 or more",
				key.Line, key.Value)
		}

		if _, seen := bounds[key.Value]; seen {
			return nil, fmt.Errorf("read bounds: line %d: %s is bounded twice", key.Line, key.Value)
		}

		bounds[key.Value] = bound
	}

	return bounds, nil
}

// Write returns bounds as a bounds file: its header, then each ratchet and its
// bound, sorted by name, so the same bounds are always the same file.
func Write(bounds Bounds) (string, error) {
	names := make([]string, 0, len(bounds))
	for name := range bounds {
		names = append(names, name)
	}

	slices.Sort(names)

	var b bytes.Buffer

	b.WriteString(header)

	for _, name := range names {
		if name == "" {
			return "", errEmptyName
		}

		if bounds[name] < 0 {
			return "", fmt.Errorf("write bounds: %s has the bound %d, below 0", name, bounds[name])
		}

		key, err := yaml.Marshal(name)
		if err != nil {
			return "", fmt.Errorf("write bounds: %w", err)
		}

		fmt.Fprintf(&b, "%s: %d\n", strings.TrimSuffix(string(key), "\n"), bounds[name])
	}

	return b.String(), nil
}

// errEmptyName is a ratchet with no name, which no bounds file can hold.
var errEmptyName = errors.New("a ratchet has no name")
