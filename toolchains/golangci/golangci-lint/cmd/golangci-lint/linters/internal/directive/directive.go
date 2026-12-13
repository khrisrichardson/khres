// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directive reads the directives of a Dagger function's doc comment,
// such as +check and +generate, which mark the function a check or a
// generator.
package directive

import (
	"go/ast"
	"strings"
)

const (
	// Check marks a function a check.
	Check = "+check"
	// Generate marks a function a generator.
	Generate = "+generate"
)

// Lines returns the lines of doc as their text, without each line's // and
// the one space that follows it, so a directive reads as the line itself.
func Lines(doc *ast.CommentGroup) []string {
	if doc == nil {
		return nil
	}

	lines := make([]string, 0, len(doc.List))
	for _, c := range doc.List {
		lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(c.Text, "//"), " "))
	}

	return lines
}

// Has reports whether doc holds directive on a line of its own, alone or
// with arguments, as +default="x" holds +default.
func Has(doc *ast.CommentGroup, directive string) bool {
	for _, l := range Lines(doc) {
		l = strings.TrimSpace(l)
		if l == directive || strings.HasPrefix(l, directive+" ") ||
			strings.HasPrefix(l, directive+"=") {
			return true
		}
	}

	return false
}
