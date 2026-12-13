// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive

import (
	"go/ast"
	"slices"
	"testing"
)

// doc returns a doc comment of lines, each written as a // comment.
func doc(lines ...string) *ast.CommentGroup {
	g := &ast.CommentGroup{}
	for _, l := range lines {
		g.List = append(g.List, &ast.Comment{Text: l})
	}

	return g
}

// A directive is found alone or with arguments, never as part of a word or a
// sentence.
func TestHas(t *testing.T) {
	for _, tc := range []struct {
		doc  *ast.CommentGroup
		want bool
	}{
		{doc("// Lint fails when ...", "//", "// +check"), true},
		{doc("//+check"), true},
		{doc("// +check   "), true},
		{doc("// +check=true"), true},
		{doc("// +checks"), false},
		{doc("// runs +check later"), false},
		{nil, false},
	} {
		if got := Has(tc.doc, Check); got != tc.want {
			t.Errorf("Has(%q, %s) = %v, want %v", Lines(tc.doc), Check, got, tc.want)
		}
	}
}

// Lines drops each line's // and the one space after it, and no more.
func TestLines(t *testing.T) {
	got := Lines(doc("// Summary.", "//", "//  indented"))
	if want := []string{"Summary.", "", " indented"}; !slices.Equal(got, want) {
		t.Errorf("Lines = %q, want %q", got, want)
	}
}
