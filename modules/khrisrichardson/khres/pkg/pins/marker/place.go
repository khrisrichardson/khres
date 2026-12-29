// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"strings"
)

// Placed is a pin of a file, and where in the file's text its value stands.
type Placed struct {
	Pin

	// Name is what the value holds before the version, such as an image's repository.
	Name string
	// From is the byte the version and what fixes its content start at, without a name
	// before them or the quotes, and To the one after them.
	From, To int
	// Start is the byte the value starts at as it is written, with its quotes, and End the
	// one after it. Write may change its quotes.
	Start, End int
}

// PlacedInGo returns the pins Read returns of contents, the text of a Go file, each
// with where it stands.
func PlacedInGo(contents string) ([]Placed, error) {
	return placedIn(".go", contents)
}

// PlacedInYAML returns the pins Read returns of contents, the text of a YAML file, each
// with where it stands. It leaves out a value of several lines, which Write does not write.
func PlacedInYAML(contents string) ([]Placed, error) {
	return placedIn(".yaml", contents)
}

// placedIn returns the pins of contents, the text of a file whose name ends with
// extension, but those that Write does not write.
func placedIn(extension, contents string) ([]Placed, error) {
	found, err := readHeld(extension, contents)
	if err != nil {
		// Without the file's name, which only the caller knows.
		return nil, errors.Unwrap(err)
	}

	lines := strings.SplitAfter(contents, "\n")
	placed := make([]Placed, 0, len(found))

	for i := range found {
		h := &found[i]
		if h.token.Old == "" {
			continue
		}

		var before int
		for _, line := range lines[:h.token.Line-1] {
			before += len(line)
		}

		before += len(string([]rune(lines[h.token.Line-1])[:h.token.Column-1]))

		name, _ := strings.CutSuffix(h.value, h.held())
		p := Placed{Pin: h.Pin, Name: name, Start: before, End: before + len(h.token.Old)}

		// Inside its quotes. A value written with an escape is all of what they hold.
		p.From, p.To = p.Start, p.End
		if strings.ContainsAny(h.token.Old[:1], "\"'`") {
			p.From, p.To = p.Start+1, p.End-1
		}

		if strings.HasSuffix(contents[p.From:p.To], h.held()) {
			p.From = p.To - len(h.held())
		}

		p.File = ""
		placed = append(placed, p)
	}

	return placed, nil
}
