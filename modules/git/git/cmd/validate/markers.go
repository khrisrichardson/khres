// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"strings"
)

// markerLength is how many times Git repeats a marker's character.
const markerLength = 7

// markers are the lines Git writes around a conflict it leaves in a file: the
// start of our side, the base, in diff3 style, and the end of theirs, each
// alone on its line or followed by a space and a label. The line between the
// sides, seven = signs, is left out: Markdown underlines a heading with it.
var markers = []string{
	strings.Repeat("<", markerLength),
	strings.Repeat("|", markerLength),
	strings.Repeat(">", markerLength),
}

// conflicts returns, as file:line: text, each line of contents, the file
// named file, that begins with a conflict marker. A binary file, one that
// holds a NUL byte, as Git tells one apart, has none.
func conflicts(file string, contents []byte) []string {
	if bytes.IndexByte(contents, 0) >= 0 {
		return nil
	}

	var found []string

	n := 0
	for line := range strings.Lines(string(contents)) {
		n++

		line = strings.TrimRight(line, "\r\n")
		for _, m := range markers {
			if line == m || strings.HasPrefix(line, m+" ") {
				found = append(found, fmt.Sprintf("%s:%d: %s", file, n, line))

				break
			}
		}
	}

	return found
}
