// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package inplace edits YAML in its own text: it replaces a scalar where the
// parser read it, rendered as the encoder writes it in the scalar's style, so the
// rest of the file, layout and comments included, stays as written. It imports
// nothing of Dagger.
package inplace

import (
	"bytes"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Scalar returns node, a scalar, as a YAML encoder writes it in its style and
// tag, without its comments, and false when that takes more than one line. So a
// scalar written plain whose value would read as another type, such as a version
// of 1.10, comes back quoted, as it must be written to keep its type.
func Scalar(node *yaml.Node) (string, bool) {
	scalar := *node
	scalar.Content, scalar.HeadComment, scalar.LineComment, scalar.FootComment = nil, "", "", ""
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	if err := enc.Encode(&scalar); err != nil {
		return "", false
	}
	if err := enc.Close(); err != nil {
		return "", false
	}
	text := strings.TrimSuffix(b.String(), "\n")
	return text, text != "" && !strings.Contains(text, "\n")
}

// Replacement is one token of a text to replace: Old, at the line and column a
// YAML parser read it from, both from 1, the column in runes, by New.
type Replacement struct {
	Line, Column int
	Old, New     string
}

// Replace returns text with each replacement made in place, so the rest of the
// text, layout and comments included, stays as written. It is false when the
// text does not hold a replacement's Old where the parser read it.
func Replace(text string, rs []Replacement) (string, bool) {
	rs = slices.Clone(rs)
	// Right to left within a line, so one replacement does not move the next.
	slices.SortFunc(rs, func(a, b Replacement) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return b.Column - a.Column
	})
	lines := strings.SplitAfter(text, "\n")
	for _, r := range rs {
		if r.Line < 1 || r.Line > len(lines) {
			return "", false
		}
		line := []rune(lines[r.Line-1])
		at := r.Column - 1
		if at < 0 || at > len(line) || !strings.HasPrefix(string(line[at:]), r.Old) {
			return "", false
		}
		lines[r.Line-1] = string(line[:at]) + r.New + strings.TrimPrefix(string(line[at:]), r.Old)
	}
	return strings.Join(lines, ""), true
}
