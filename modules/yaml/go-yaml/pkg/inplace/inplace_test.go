// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package inplace_test

import (
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
)

// version is a value the tests write.
const version = "v1"

// A scalar is written as an encoder writes it in its style, quoted where its
// value would otherwise read as another type, and only when it fits on a line.
func TestScalar(t *testing.T) {
	str := func(value string, style yaml.Style) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value, Style: style}
	}
	for _, tt := range []struct {
		node *yaml.Node
		want string
		ok   bool
	}{
		{str(version, 0), version, true},
		{str(version, yaml.DoubleQuotedStyle), `"v1"`, true},
		{str(version, yaml.SingleQuotedStyle), `'v1'`, true},
		{str(`a"b`, yaml.DoubleQuotedStyle), `"a\"b"`, true},
		{str("1.10", 0), `"1.10"`, true},
		{str("a\nb", yaml.LiteralStyle), "", false},
	} {
		got, ok := inplace.Scalar(tt.node)
		if ok != tt.ok || ok && got != tt.want {
			t.Errorf("Scalar(%q, %v) = %q, %v; want %q, %v",
				tt.node.Value, tt.node.Style, got, ok, tt.want, tt.ok)
		}
	}
}

// A replacement is made where the parser read the old token, right to left
// within a line, and fails when the token is not there.
func TestReplace(t *testing.T) {
	const text = "a: v1 # c\nb: [v1, v1]\n"

	got, ok := inplace.Replace(text, []inplace.Replacement{
		{Line: 2, Column: 5, Old: version, New: "v22"},
		{Line: 1, Column: 4, Old: version, New: "v2"},
		{Line: 2, Column: 9, Old: version, New: "v3"},
	})
	if want := "a: v2 # c\nb: [v22, v3]\n"; !ok || got != want {
		t.Errorf("Replace = %q, %v; want %q", got, ok, want)
	}

	if _, ok := inplace.Replace(
		text, []inplace.Replacement{{Line: 1, Column: 1, Old: version, New: "x"}},
	); ok {
		t.Error("Replace made a replacement where the token is not")
	}

	if _, ok := inplace.Replace(
		text, []inplace.Replacement{{Line: 9, Column: 1, Old: version, New: "x"}},
	); ok {
		t.Error("Replace made a replacement past the last line")
	}
}
