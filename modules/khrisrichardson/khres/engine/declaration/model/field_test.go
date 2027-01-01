// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package model_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// TestIntegerField checks that a floor may raise an IntegerField, in YAML and in JSON and however
// the value is written, and that what is no rise or no integer is refused.
func TestIntegerField(t *testing.T) {
	const nine = "n: 9\n"

	for _, tc := range []struct {
		name, was, is string
		// says is what the error says, or empty for a rise.
		says string
	}{
		{"a rise", nine, "n: 10\n", ""},
		{"a rise from below zero", "n: -2\n", "n: -1\n", ""},
		{"a rise past 64 bits", "n: 18446744073709551616\n", "n: 18446744073709551617\n", ""},
		{"a rise in quotes", "n: \"9\" # held\n", "n: '10' # held\n", ""},
		{"a rise in JSON", "{\n  \"n\": 9,\n  \"o\": 1\n}\n", "{\n  \"n\": 10,\n  \"o\": 1\n}\n", ""},
		{"a fall", "n: 10\n", nine, "no rise"},
		{"only the quotes", nine, "n: \"9\"\n", "no rise"},
		{"a word", nine, "n: ten\n", "the field n: \"ten\" is no integer"},
		{"a fraction", nine, "n: 9.5\n", "\"9.5\" is no integer"},
		{"a leading zero", nine, "n: 010\n", "\"010\" is no integer"},
		{"from a word", "n: ten\n", "n: 11\n", "\"ten\" is no integer"},
		{"a list", nine, "n: [10]\n", "is not one value"},
	} {
		part := model.IntegerField("n")
		was, is := masked(t, part, tc.was), masked(t, part, tc.is)

		kept, rose, err := part.Rises(was.Values, is.Values)
		if tc.says != "" {
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("%s: Rises = %v, want an error that says %q", tc.name, err, tc.says)
			}

			continue
		}

		if err != nil || !slices.Equal(kept, was.Values) || !slices.Equal(rose, []string{"n"}) {
			t.Errorf("%s: Rises = %q, %q, %v", tc.name, kept, rose, err)
		}

		if was.Text != is.Text {
			t.Errorf("%s: the text besides the field differs: %q and %q", tc.name, was.Text, is.Text)
		}
	}
}

// TestRisesInDocuments checks that Rises compares a field of each document of a file with that of
// the same document before.
func TestRisesInDocuments(t *testing.T) {
	part := model.IntegerField("n")
	was := masked(t, part, "n: 1\n---\nn: 5\n").Values

	kept, rose, err := part.Rises(was, masked(t, part, "n: 2\n---\nn: 5\n").Values)
	if err != nil || !slices.Equal(kept, was) || !slices.Equal(rose, []string{"n"}) {
		t.Errorf("a rise in the first: Rises = %q, %q, %v", kept, rose, err)
	}

	if _, _, err := part.Rises(was, masked(t, part, "n: 2\n---\nn: 4\n").Values); err == nil {
		t.Error("a fall in the second: Rises succeeded")
	}
}

// masked returns contents as part masks it.
func masked(t *testing.T, part model.Part, contents string) model.Masked {
	t.Helper()

	m, err := part.Mask(contents)
	if err != nil {
		t.Fatal(err)
	}

	return m
}
