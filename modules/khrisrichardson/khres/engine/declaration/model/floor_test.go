// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package model_test

import (
	"cmp"
	"slices"
	"strconv"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// ordered is a kind of part whose values are integers, ordered as such.
var ordered = &model.PartKind{
	Name: "Ordered",
	Owns: "number",
	Order: func(_, a, b string) (int, error) {
		x, err := strconv.Atoi(a)
		if err != nil {
			return 0, err
		}

		y, err := strconv.Atoi(b)
		if err != nil {
			return 0, err
		}

		return cmp.Compare(x, y), nil
	},
}

// A floor is a Shared output of a part whose kind orders its values, and only
// that.
func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		o    model.Output
		ok   bool
	}{
		{"an owner", model.Output{Kind: model.Shared, Part: ordered.Part()}, true},
		{"a floor of an ordered part", model.Output{
			Kind: model.Shared, Part: ordered.Part(), Floor: true,
		}, true},
		{"a floor of a part with no order", model.Output{
			Kind: model.Shared, Part: model.Field("a"), Floor: true,
		}, false},
		{"a floor of a whole file", model.Output{Kind: model.Exclusive, Floor: true}, false},
		{"a floor of a normalizer's claim", model.Output{
			Kind: model.Shared, Part: model.Layout(), Floor: true,
		}, false},
		{"a floor of a Cleanup", model.Output{
			Kind: model.Shared, Part: model.Cleanup(), Floor: true,
		}, false},
	} {
		if err := tc.o.Validate(); (err == nil) != tc.ok {
			t.Errorf("%s: Validate = %v, want ok %v", tc.name, err, tc.ok)
		}
	}
}

// Rises sets back each value that rose and names it, and fails for one that
// fell or that the kind cannot order; a value added or dropped is left for
// the caller, which compares what Rises returns with what was.
func TestRises(t *testing.T) {
	p := ordered.Part()
	was := []model.Value{{"a", "1"}, {"b", "2"}}

	kept, rose, err := p.Rises(was, []model.Value{{"a", "3"}, {"b", "2"}})
	if err != nil || !slices.Equal(kept, was) || !slices.Equal(rose, []string{"a"}) {
		t.Errorf("a rise: Rises = %v, %v, %v", kept, rose, err)
	}

	added := []model.Value{{"a", "1"}, {"b", "2"}, {"c", "1"}}
	if kept, rose, err = p.Rises(was, added); err != nil || !slices.Equal(kept, added) || rose != nil {
		t.Errorf("an added value: Rises = %v, %v, %v", kept, rose, err)
	}

	if _, _, err := p.Rises(was, []model.Value{{"a", "0"}, {"b", "2"}}); err == nil {
		t.Error("a fall: Rises succeeded")
	}

	if _, _, err := p.Rises(was, []model.Value{{"a", "x"}, {"b", "2"}}); err == nil {
		t.Error("a value the kind cannot order: Rises succeeded")
	}

	if _, _, err := model.Field("a").Rises(was, []model.Value{{"a", "3"}, {"b", "2"}}); err == nil {
		t.Error("a part with no order: Rises succeeded")
	}
}
