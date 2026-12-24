// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package table writes Markdown tables as Prettier lays them out, so that a
// generator's table is one Prettier leaves alone, with no Prettier in the
// generator.
//
// Prettier pads each column to its widest cell, unless its proseWrap option is
// never and a row is wider than its printWidth: that layout is not written
// here.
//
// It rests on Go's text library, for the width of a character.
package table

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/width"
)

// minWidth is the width of the narrowest column: that of the line under its
// header.
const minWidth = 3

// Write returns the table with header and rows, its columns aligned to the
// left. Each row holds a cell, already Markdown, for each of header.
func Write(header []string, rows [][]string) string {
	widths := make([]int, 0, len(header))
	for i, name := range header {
		widest := max(minWidth, columns(name))

		for _, row := range rows {
			widest = max(widest, columns(row[i]))
		}

		widths = append(widths, widest)
	}

	var b strings.Builder

	line := func(cells []string) {
		for i, c := range cells {
			b.WriteString("| " + c + strings.Repeat(" ", widths[i]-columns(c)+1))
		}

		b.WriteString("|\n")
	}

	line(header)

	under := make([]string, len(header))
	for i, w := range widths {
		under[i] = ":" + strings.Repeat("-", w-1)
	}

	line(under)

	for _, row := range rows {
		line(row)
	}

	return b.String()
}

// columns returns how many columns s takes, as Prettier counts them: two for a
// wide character, and none for one that joins the character before it.
func columns(s string) int {
	n := 0

	for _, r := range s {
		switch kind := width.LookupRune(r).Kind(); {
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cc, unicode.Cf):
		case kind == width.EastAsianWide || kind == width.EastAsianFullwidth:
			n += 2
		default:
			n++
		}
	}

	return n
}

// Folded returns table in a <details> element whose summary is summary, so a
// long table takes one line until its reader opens it.
func Folded(table, summary string) string {
	return "<details><summary>" + summary + "</summary>\n\n" + table + "\n</details>\n"
}

// Link returns text linked from a file in dir to file, at line when it is not
// zero, with the path relative to dir.
func Link(dir, text, file string, line int) (string, error) {
	rel, err := filepath.Rel(dir, file)
	if err != nil {
		return "", err
	}

	target := filepath.ToSlash(rel)
	if line > 0 {
		target += fmt.Sprintf("#L%d", line)
	}

	return "[" + text + "](" + target + ")", nil
}

// codeSpan is a Markdown code span, whose text is shown as written: between
// two backticks, or between two pairs, capturing what the pairs hold.
var codeSpan = regexp.MustCompile("``([^`]+)``|`[^`]*`")

// bareURL is a URL written as text, without the punctuation that ends a
// sentence or closes a quote after it.
var bareURL = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `]*[^\s<>"'.,;:)` + "`" + `]`)

// spaces matches the space between words, which Markdown shows as one.
var spaces = regexp.MustCompile(`\s+`)

// Cell returns prose s, such as a doc comment's text, as a cell that shows it
// as written: | escaped, since it separates columns, and, outside code spans, <
// and what would mark emphasis escaped, so a placeholder such as <hex> is not
// read as HTML, and each URL made a link.
func Cell(s string) string {
	var b strings.Builder

	s = codeSpan.ReplaceAllStringFunc(spaces.ReplaceAllString(s, " "), func(span string) string {
		return "`" + strings.Trim(span, "`") + "`"
	})

	last := 0
	for _, span := range codeSpan.FindAllStringIndex(s, -1) {
		b.WriteString(prose(s[last:span[0]]))
		b.WriteString(s[span[0]:span[1]])
		last = span[1]
	}

	b.WriteString(prose(s[last:]))

	return strings.ReplaceAll(b.String(), "|", `\|`)
}

// prose returns s, text outside code spans, escaped, with each URL in it
// written as an autolink.
func prose(s string) string {
	var b strings.Builder

	last := 0
	for _, url := range bareURL.FindAllStringIndex(s, -1) {
		b.WriteString(escaped(s[last:url[0]]))
		b.WriteString("<" + s[url[0]:url[1]] + ">")
		last = url[1]
	}

	b.WriteString(escaped(s[last:]))

	return b.String()
}

// outerUnderscores matches the underscores that start or end a word, which
// mark emphasis; those inside one, as in a_b, do not.
var outerUnderscores = regexp.MustCompile(`(^|[^\pL\pN_])(_+)|(_+)([^\pL\pN_]|$)`)

// escaped returns s with what Markdown would read as HTML or emphasis escaped.
func escaped(s string) string {
	s = strings.NewReplacer("<", `\<`, "*", `\*`).Replace(s)

	return outerUnderscores.ReplaceAllStringFunc(s, func(m string) string {
		return strings.ReplaceAll(m, "_", `\_`)
	})
}
