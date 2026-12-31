// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
)

// text is a value or a comment of a file whose comments start with a #, and where it stands.
type text struct {
	// symbol names what a value is of, and value is the string it is.
	symbol, value string
	// plain is whether a value is a string of one line that is written as it is, but for
	// quotes around it.
	plain bool
	// raw is the text as the file has it, and offset the byte it starts at.
	raw    string
	offset int
	// start and end are the lines it starts and ends on, from 1.
	start, end int
}

// textOf returns raw, which starts at the byte offset of contents.
func textOf(contents string, offset int, raw string) text {
	start := strings.Count(contents[:offset], "\n") + 1

	return text{raw: raw, offset: offset, start: start, end: start + strings.Count(raw, "\n")}
}

// before returns the text before t on the line it starts on.
func (t *text) before(contents string) string {
	return contents[strings.LastIndex(contents[:t.offset], "\n")+1 : t.offset]
}

// pinsBeside returns the pin that each of comments that holds a marker makes of the one of
// values on its line. All of them are of contents, a file of a kind that no setter writes.
func pinsBeside(contents string, comments, values []text, kind string) ([]held, error) {
	var pins []held

	for i := range comments {
		c := &comments[i]
		if len(Key.Marked(c.raw)) == 0 {
			continue
		}

		// A comment alone on its line that says something before a marker is text.
		if strings.TrimSpace(c.before(contents)) == "" && !startsMarked(c.raw) {
			continue
		}

		if err := noSetter(c.raw, kind); err != nil {
			return nil, at(c.start, err)
		}

		pin, err := pinBeside(contents, c, values)
		if err != nil {
			return nil, at(c.start, err)
		}

		pins = append(pins, pin)
	}

	return pins, nil
}

// startsMarked reports whether comment starts with a marker.
func startsMarked(comment string) bool {
	said := strings.TrimSpace(strings.TrimPrefix(comment, "#"))

	return strings.HasPrefix(said, Key.Search())
}

// noSetter refuses comment, which holds a marker, when it names a setter too, since none
// writes a file of kind.
func noSetter(comment, kind string) error {
	if strings.Contains(comment, setters.Default.Search()) {
		return fmt.Errorf("no setter writes %s: write the marker alone", kind)
	}

	return nil
}

// plainValues returns those of texts that are a plain string.
func plainValues(texts []text) []Value {
	var values []Value

	for i := range texts {
		if texts[i].plain {
			values = append(values, Value{Line: texts[i].start, Text: texts[i].value})
		}
	}

	return values
}

// pinBeside returns the pin that comment, which holds a marker, makes of the one of values
// on its line.
func pinBeside(contents string, comment *text, values []text) (held, error) {
	var beside []*text

	for i := range values {
		if v := &values[i]; v.start <= comment.start && comment.start <= v.end {
			beside = append(beside, v)
		}
	}

	if len(beside) != 1 || !beside[0].plain || beside[0].raw == "" {
		return held{}, errBeside
	}

	return pinnedBy(contents, comment.raw, beside[0])
}

// pinnedBy returns the pin that comment, which holds a marker, makes of the value of.
func pinnedBy(contents, comment string, of *text) (held, error) {
	pin, _, err := pinOf(comment, of.value)
	if err != nil {
		return held{}, err
	}

	pin.Line, pin.Symbol = of.start, of.symbol

	return held{
		Pin: pin, value: of.value,
		token: inplace.Replacement{
			Line: of.start, Column: utf8.RuneCountInString(of.before(contents)) + 1, Old: of.raw,
		},
		written: func(value string) (string, bool) {
			quote := ""
			if strings.ContainsAny(of.raw[:1], `"'`) {
				quote = of.raw[:1]
			}

			// No version, digest or name needs an escape or quotes. Write refuses a value that
			// does, since it reads back as another.
			return quote + value + quote, true
		},
	}, nil
}
