// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"slices"
	"strings"
	"unicode"
)

// pinsAbove returns the pin that each marker of contents makes of the one of values that
// starts on the line below it. All of them are of a file of a kind in which a comment has a
// line of its own, and starts with one of the characters of starts. A marker that stands
// elsewhere is refused with misplaced.
func pinsAbove(
	contents string, values []text, starts, kind string, misplaced error,
) ([]held, error) {
	comments, err := markersAlone(contents, starts, kind, misplaced)
	if err != nil {
		return nil, err
	}

	pins := make([]held, 0, len(comments))

	for i := range comments {
		below := slices.DeleteFunc(slices.Clone(values), func(v text) bool {
			return v.start != comments[i].start+1
		})
		if len(below) != 1 || !below[0].plain || below[0].raw == "" {
			return nil, at(comments[i].start, misplaced)
		}

		pin, err := pinnedBy(contents, comments[i].raw, &below[0])
		if err != nil {
			return nil, at(comments[i].start, err)
		}

		pins = append(pins, pin)
	}

	return pins, nil
}

// markersAlone returns the lines of contents that are a comment that starts with a marker,
// each as one that starts with a #. A marker on any other line is refused with misplaced, but
// in a comment that says something before it, which is text.
func markersAlone(contents, starts, kind string, misplaced error) ([]text, error) {
	var (
		comments []text
		offset   int
	)

	for line := range strings.Lines(contents) {
		trimmed := strings.TrimSpace(line)
		comment := textOf(contents, offset+strings.Index(line, trimmed), trimmed)
		offset += len(line)

		if trimmed == "" || !strings.ContainsAny(trimmed[:1], starts) {
			// Here a # starts no comment, but what follows it was meant as one.
			if len(Key.Marked("# "+trimmed)) > 0 {
				return nil, at(comment.start, misplaced)
			}

			continue
		}

		comment.raw = "#" + trimmed[1:]
		if len(Key.Marked(comment.raw)) == 0 || !startsMarked(comment.raw) {
			continue
		}

		if err := noSetter(comment.raw, kind); err != nil {
			return nil, at(comment.start, err)
		}

		comments = append(comments, comment)
	}

	return comments, nil
}

// words finds the words of a part of a file, one after another, from the byte at of contents to
// the byte end.
type words struct {
	contents string
	at, end  int
}

// next returns the byte that the next word that is written starts at, and false when none is.
// A comment between the lines of the part holds no word of it.
func (w *words) next(word string) (int, bool) {
	for from := w.at; from <= w.end; {
		found := strings.Index(w.contents[from:w.end], word)
		if found < 0 {
			return 0, false
		}

		start := from + found
		before := w.contents[strings.LastIndex(w.contents[:start], "\n")+1 : start]
		after := w.contents[start+len(word) : w.end]

		starts := before == "" || strings.TrimRightFunc(before, unicode.IsSpace) != before
		ends := after == "" || strings.TrimLeftFunc(after, unicode.IsSpace) != after

		if starts && ends && !strings.HasPrefix(strings.TrimSpace(before), "#") {
			w.at = start + len(word)

			return start, true
		}

		from = start + 1
	}

	return 0, false
}
