// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
)

// marks finds a marker in a text, whether or not a parser reads it as a comment.
// The parser drops some comments, such as one after the [ of a list, so what it
// reads is counted against these.
var marks = regexp.MustCompile(`(?m)(?:^|\s)#[ \t]*` + regexp.QuoteMeta(Key.Search()))

// readYAML returns the pins of contents, YAML of one document or several.
func readYAML(contents string) ([]held, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))

	var pins []held

	lines := strings.Split(contents, "\n")

	// known counts the markers that are read, or are text of a value.
	known := 0

	for {
		var doc yaml.Node

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return pins, unread(contents, lines, pinsOf(pins), known)
		}

		if err != nil {
			return nil, fmt.Errorf("read the YAML: %w", err)
		}

		r := yamlReader{values: map[int]int{}}
		if err := r.read(&doc, "", false); err != nil {
			return nil, err
		}

		for i := range r.pins {
			// A value of several lines has its marker on another than its first.
			if line := r.pins[i].Line; r.values[line] > 1 || !marks.MatchString(lines[line-1]) {
				return nil, at(line, errBeside)
			}
		}

		pins = append(pins, r.pins...)
		known += len(r.pins) + r.text
	}
}

// unread returns an error when contents, whose lines are lines, holds more
// markers than known, naming each line whose marker is none of pins'.
func unread(contents string, lines []string, pins []Pin, known int) error {
	if len(marks.FindAllString(contents, -1)) <= known {
		return nil
	}

	var at []string

	for i, line := range lines {
		pinned := slices.ContainsFunc(pins, func(p Pin) bool { return p.Line == i+1 })
		if marks.MatchString(line) && !pinned {
			at = append(at, strconv.Itoa(i+1))
		}
	}

	return fmt.Errorf("line %s: %w", strings.Join(at, " or "), errBeside)
}

// yamlReader reads the pins of one document.
type yamlReader struct {
	pins []held
	// values counts the scalar values that start on each line.
	values map[int]int
	// text counts the markers that are text of a scalar, as in a block of
	// YAML that a value holds.
	text int
}

// read reads node, which symbol names, and every node under it. key says that
// node is a mapping's key, which holds no value.
func (r *yamlReader) read(node *yaml.Node, symbol string, key bool) error {
	if node.Kind == yaml.ScalarNode {
		r.text += len(marks.FindAllString(node.Value, -1))
	}

	value := node.Kind == yaml.ScalarNode && !key
	if value {
		r.values[node.Line]++
	}

	pin, ok, err := pinOf(node.LineComment, node.Value)

	switch {
	case !value && len(Key.Marked(node.LineComment)) > 0,
		ok && node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return at(node.Line, errBeside)
	case err != nil:
		return at(node.Line, err)
	case ok:
		pin.Line, pin.Symbol = node.Line, symbol
		r.pins = append(r.pins, heldBy(node, &pin))
	}

	return r.under(node, symbol)
}

// heldBy returns pin with node, the scalar that holds it.
func heldBy(node *yaml.Node, pin *Pin) held {
	// A token that does not fit on one line is empty, which Write refuses.
	old, _ := inplace.Scalar(node)

	return held{
		Pin: *pin, value: node.Value,
		token: inplace.Replacement{Line: node.Line, Column: node.Column, Old: old},
		written: func(value string) (string, bool) {
			scalar := *node
			scalar.Value = value

			// The value takes the type its text reads as in the scalar's style,
			// unless the file tags it, as it would if it were typed in.
			if node.Style&yaml.TaggedStyle == 0 {
				scalar.Tag = ""
			}

			return inplace.Scalar(&scalar)
		},
	}
}

// under reads the nodes under node, which symbol names.
func (r *yamlReader) under(node *yaml.Node, symbol string) error {
	for i, child := range node.Content {
		name, key := symbol, false

		switch node.Kind {
		case yaml.MappingNode:
			key = i%2 == 0
			name = strings.TrimPrefix(symbol+"."+node.Content[i-i%2].Value, ".")
		case yaml.SequenceNode:
			name = symbol + "[" + strconv.Itoa(i) + "]"
		case yaml.DocumentNode, yaml.ScalarNode, yaml.AliasNode:
			// A document's value has no key, and the others hold no nodes.
		}

		if err := r.read(child, name, key); err != nil {
			return err
		}
	}

	return nil
}
