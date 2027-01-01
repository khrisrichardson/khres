// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"regexp"
	"slices"
	"strings"
)

// Openers are what a comment starts with in the languages that a pin's marker may be found in,
// as the alternatives of a pattern, but the quotation mark of Visual Basic, which more often
// starts a string.
const Openers = `#|//|;|--|/\*|<!--|%`

// opened finds a pin's marker at the start of a comment that a language of its own starts.
var opened = regexp.MustCompile(`(^|\s)(?:` + Openers + `)([ \t]*` +
	regexp.QuoteMeta(Key.Search()) + `[ \t]*pkg:)`)

// InText returns the lines of file, whose text is contents, that hold a marker inside a
// string, from 1, such as one of a script that writes a file or of a script in YAML. Read
// takes such a marker for text, so nothing moves the version beside it. A comment that says
// something before a marker is an example, and is left out. So are the strings of a Go file,
// which writes markers for others. It fails when Read does.
func InText(file, contents string) ([]int, error) {
	pins, err := Read(file, contents)
	if err != nil || !Reads(file) || strings.HasSuffix(file, ".go") {
		return nil, err
	}

	// A marker of these has a line of its own, and Read refuses it on any other.
	if isDockerfile(file) || isUnit(file) {
		return nil, nil
	}

	var (
		found []int
		line  int
	)

	for text := range strings.Lines(contents) {
		line++

		// A string may hold a file of any language, such as SQL, whose comments start with --.
		comment := another.ReplaceAllString(" "+strings.TrimSpace(text), "$1#")
		comment = opened.ReplaceAllString(comment, "$1#$2")

		if !marks.MatchString(comment) {
			continue
		}

		trimmed := strings.TrimSpace(comment)
		isExample := strings.HasPrefix(trimmed, "#") && !startsMarked(trimmed)
		isPin := slices.ContainsFunc(pins, func(p Pin) bool { return p.Line == line })

		if !isExample && !isPin {
			found = append(found, line)
		}
	}

	return found, nil
}
