// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive_test

import (
	"go/ast"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/internal/directive"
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
		if got := directive.Has(tc.doc, directive.Check); got != tc.want {
			t.Errorf("Has(%q, %s) = %v, want %v", directive.Lines(tc.doc), directive.Check, got, tc.want)
		}
	}
}

// Lines drops each line's // and the one space after it, and no more.
func TestLines(t *testing.T) {
	got := directive.Lines(doc("// Summary.", "//", "//  indented"))
	if want := []string{"Summary.", "", " indented"}; !slices.Equal(got, want) {
		t.Errorf("Lines = %q, want %q", got, want)
	}
}
