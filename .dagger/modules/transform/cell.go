// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"strings"
)

// codeSpan is a Markdown code span, whose text is shown as written.
var codeSpan = regexp.MustCompile("`[^`]*`")

// bareURL is a URL written as text, without the punctuation that ends a
// sentence or closes a quote after it.
var bareURL = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `]*[^\s<>"'.,;:)` + "`" + `]`)

// cell returns prose s, such as a doc comment's text, as a cell of a Markdown
// table: | escaped, since it separates columns, and, outside code spans, < escaped,
// so a placeholder such as <hex> is not read as HTML, and each URL made a link.
func cell(s string) string {
	var b strings.Builder

	last := 0
	for _, span := range codeSpan.FindAllStringIndex(s, -1) {
		b.WriteString(prose(s[last:span[0]]))
		b.WriteString(s[span[0]:span[1]])
		last = span[1]
	}

	b.WriteString(prose(s[last:]))

	return strings.ReplaceAll(b.String(), "|", `\|`)
}

// prose returns s, text outside code spans, with < escaped and each URL
// written as an autolink.
func prose(s string) string {
	s = strings.ReplaceAll(s, "<", `\<`)

	return bareURL.ReplaceAllString(s, "<$0>")
}
