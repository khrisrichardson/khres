// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package model_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// TestMeets checks that two ranges meet when they share a byte or a place where one
// holds nothing, whichever comes first, and not when they only touch.
func TestMeets(t *testing.T) {
	at := func(from, to int) model.Range { return model.Range{From: from, To: to} }

	for name, tc := range map[string]struct {
		one, two model.Range
		want     bool
	}{
		"apart":                        {at(1, 3), at(5, 7), false},
		"end to start":                 {at(1, 3), at(3, 7), false},
		"overlapping":                  {at(1, 4), at(3, 7), true},
		"one inside the other":         {at(1, 9), at(3, 7), true},
		"the same":                     {at(1, 3), at(1, 3), true},
		"an empty one inside another":  {at(1, 9), at(3, 3), true},
		"an empty one where one ends":  {at(1, 3), at(3, 3), false},
		"an empty one where one opens": {at(3, 9), at(3, 3), false},
		"two empty at one place":       {at(3, 3), at(3, 3), true},
		"two empty apart":              {at(3, 3), at(4, 4), false},
	} {
		if got := tc.one.Meets(tc.two); got != tc.want {
			t.Errorf("%s: Meets = %v, want %v", name, got, tc.want)
		}

		if got := tc.two.Meets(tc.one); got != tc.want {
			t.Errorf("%s, turned round: Meets = %v, want %v", name, got, tc.want)
		}
	}
}

// TestRangesHold checks what of a file a value's range holds: all its owner may write,
// from right after its key or marker, and nothing of what is around it.
func TestRangesHold(t *testing.T) {
	for name, tc := range map[string]struct {
		part     model.Part
		contents string
		want     []string
	}{
		"a region": {
			model.Regions(), "<!-- BEGIN a -->\n1\n2\n<!-- END a -->\n3\n", []string{"1\n2\n"},
		},
		"a field":          {model.Field("a"), "a: 1 # one\nb: 2\n", []string{" 1 # one\n"}},
		"a field of lines": {model.Field("a"), "a:\n  b: 1\n\nc: 2\n", []string{"\n  b: 1\n\n"}},
		"a field around a comment": {
			model.Field("a"), "a:\n  b: 1\n# one\n\n# two\n  c: 2\nd: 3\n",
			[]string{"\n  b: 1\n# one\n\n# two\n  c: 2\n"},
		},
		"a field above a comment": {
			model.Field("a"), "a:\n  b: 1\n\n# one\n\nd: 3\n", []string{"\n  b: 1\n\n"},
		},
		"a field above a comment, last": {
			model.Field("a"), "a:\n  b: 1\n# one\n", []string{"\n  b: 1\n"},
		},
		"a field in a field, above a comment": {
			model.Field("a", "b"), "a:\n  b:\n    c: 1\n# one\n  d: 2\n", []string{"\n    c: 1\n"},
		},
		"a field in a field, around a comment": {
			model.Field("a", "b"), "a:\n  b:\n    c: 1\n  # one\n    d: 2\n  e: 3\n",
			[]string{"\n    c: 1\n  # one\n    d: 2\n"},
		},
		"a sequence at its key's indent, around a comment": {
			model.Field("a"), "a:\n- 1\n# one\n- 2\n# two\nb: 3\n", []string{"\n- 1\n# one\n- 2\n"},
		},
		"a sequence at its key's indent, above a document": {
			model.Field("a"), "a:\n- 1\n---\n- 2\n", []string{"\n- 1\n"},
		},
		"a scalar of lines that start with #": {
			model.Field("a"), "a: |\n  # one\n  2\n  # three\n# four\nb: 5\n",
			[]string{" |\n  # one\n  2\n  # three\n"},
		},
		"a mapping in braces": {
			model.Field("a"), "a: {\n  b: 1\n# one\n} # two\nc: 3\n", []string{
				" {\n  b: 1\n# one\n} # two\n",
			},
		},
		"a sequence in brackets": {
			model.Field("a"), "a: [\n  1\n]\nb: 2\n", []string{" [\n  1\n]\n"},
		},
		"a mapping in braces in another": {
			model.Field("a", "b"), "a: {b: {\n      c: 1\n    }, d: 2}\n", []string{" {\n      c: 1\n"},
		},
		"a key with a colon":  {model.Field("a:b"), "\"a:b\" : 1\nb: 2\n", []string{" 1\n"}},
		"a TOML key":          {model.TOMLKeys("a"), "a = 1 # one\nb = 2\n", []string{" 1 # one"}},
		"a TOML key of lines": {model.TOMLKeys("a"), "a = [\n 1,\n]\nb = 2\n", []string{" [\n 1,\n]"}},
		"a TOML table": {
			model.TOMLKeys("a"), "[a]\nb = 1\n[a.c]\nd = 2\n[e]\nf = 3\n", []string{},
		},
		"a key of an inline table": {model.TOMLKeys("a.b"), "a = {b = 1}\n", []string{}},
		"a key of an array of tables": {
			model.TOMLKeys("a.b"), "[[a]]\nb = 1\n[[a]]\nb = 2\n", []string{" 1", " 2"},
		},
	} {
		m, err := tc.part.Mask(tc.contents)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		got := make([]string, 0, len(m.Ranges))
		for _, r := range m.Ranges {
			got = append(got, tc.contents[r.From:r.To])
		}

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: the ranges hold %q, want %q", name, got, tc.want)
		}
	}
}
