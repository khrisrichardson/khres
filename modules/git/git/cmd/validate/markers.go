// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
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

// conflicts returns each line of contents, the file named file, that begins
// with a conflict marker, and whether it read the file. A binary file, one
// that holds a NUL byte, as Git tells one apart, has none and is not read.
func conflicts(file string, contents []byte) (found []hit, read bool) {
	if bytes.IndexByte(contents, 0) >= 0 {
		return nil, false
	}

	n := 0
	for line := range strings.Lines(string(contents)) {
		n++

		line = strings.TrimRight(line, "\r\n")
		for _, m := range markers {
			if line == m || strings.HasPrefix(line, m+" ") {
				found = append(found, hit{file: file, line: n, text: line})

				break
			}
		}
	}

	return found, true
}
