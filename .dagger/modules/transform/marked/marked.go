// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package marked reads the marked pins of a workspace with what their files say
// around them: the setters that say what moves a pin, and the comment above it.
// The docs' tables and the pins' lookup report are written from both.
package marked

import (
	"context"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Pin is a marked pin with what its file says around it.
type Pin struct {
	marker.Pin

	// set are the setters of its line, which say what moves it, or none.
	set []khrespins.Pin
	// Comment is the comment on the lines right above it.
	Comment []string
}

// Setter returns the setter that says what moves p: the one a template of
// several is named by, such as the tag's of ${S}@sha1:${S?ref/hash/string}, or
// the first of a value that holds several facts of a file. It is empty for a
// pin with none beside it.
func (p *Pin) Setter() string {
	if len(p.set) == 0 {
		return ""
	}

	if bare, ok := khrespins.BareSetter(p.set[0].Template); ok && len(p.set) > 1 {
		return bare
	}

	return p.set[0].Setter
}

// LookedUpAt returns the source and the policy a setter's pin is looked up by, and
// false for a setter that names none. A release's files are a source each.
func LookedUpAt(setter string) (khrespins.Source, bool) {
	source, err := khrespins.SourceOf(setter)
	if err != nil {
		return source, false
	}

	source.Purl, err = khrespins.Purl(setter)

	return source, err == nil
}

// Read returns the marked pins of source, as pins.Marked does.
func Read(ctx context.Context, source tree.Tree) ([]Pin, error) {
	pins, err := khrespins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	out := make([]Pin, len(pins))
	file, lines := "", []string(nil)

	for i := range pins {
		if pins[i].File != file {
			file = pins[i].File

			contents, err := source.Contents(ctx, file)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}

			lines = strings.Split(contents, "\n")
		}

		at := pins[i].Line - 1
		set, _ := khrespins.Parse(lines[at])
		out[i] = Pin{Pin: pins[i], set: set, Comment: commentAbove(lines, at)}
	}

	return out, nil
}

// commentAbove returns the YAML comment on the lines right above the one at.
func commentAbove(lines []string, at int) []string {
	first := at
	for first > 0 && strings.HasPrefix(lines[first-1], "#") {
		first--
	}

	return lines[first:at]
}
