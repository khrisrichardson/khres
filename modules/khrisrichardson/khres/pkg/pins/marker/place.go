// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"strings"
)

// Placed is a pin of a Go file, and where in the file's text its value stands: from
// the byte From up to To. That is the version and what fixes its content, without a
// name before them or the quotes, as Write replaces them.
type Placed struct {
	Pin

	From, To int
}

// PlacedInGo returns the pins Read returns of contents, the text of a Go file, each
// with where it stands.
func PlacedInGo(contents string) ([]Placed, error) {
	found, err := readHeld(".go", contents)
	if err != nil {
		// Without the file's name, which only the caller knows.
		return nil, errors.Unwrap(err)
	}

	lines := strings.SplitAfter(contents, "\n")
	placed := make([]Placed, len(found))

	for i := range found {
		h := &found[i]

		var before int
		for _, line := range lines[:h.token.Line-1] {
			before += len(line)
		}

		before += len(string([]rune(lines[h.token.Line-1])[:h.token.Column-1]))

		// Inside its quotes. A value written with an escape is all of what they hold.
		p := Placed{Pin: h.Pin, From: before + 1, To: before + len(h.token.Old) - 1}
		if strings.HasSuffix(contents[p.From:p.To], h.Value()) {
			p.From = p.To - len(h.Value())
		}

		p.File, placed[i] = "", p
	}

	return placed, nil
}
