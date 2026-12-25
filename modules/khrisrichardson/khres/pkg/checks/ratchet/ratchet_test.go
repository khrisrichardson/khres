// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ratchet

import (
	"reflect"
	"strings"
	"testing"
)

// Ratchet names the tests use.
const (
	unknown   = "unknown"
	oversized = "oversized"
	falls     = "falls"
	rises     = "rises"
	same      = "same"
)

func TestJudge(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change Change
		want   []Finding
	}{
		{
			name: "count at its bound passes",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 5}, Counts: Counts{unknown: 5},
			},
		},
		{
			name: "count and bound fall together",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 3}, Counts: Counts{unknown: 3},
			},
		},
		{
			name: "count above its bound fails",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 5}, Counts: Counts{unknown: 6},
			},
			want: []Finding{{Ratchet: unknown, Problem: Exceeded, Count: 6, Bound: 5}},
		},
		{
			name: "raised bound fails even when the count fits",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 6}, Counts: Counts{unknown: 6},
			},
			want: []Finding{{Ratchet: unknown, Problem: Raised, Bound: 6, BaseBound: 5}},
		},
		{
			name:   "count with no bound fails",
			change: Change{Head: Bounds{}, Counts: Counts{oversized: 2}},
			want:   []Finding{{Ratchet: oversized, Problem: Unbounded, Count: 2}},
		},
		{
			name:   "a new ratchet's first bound is not a raise",
			change: Change{Base: Bounds{}, Head: Bounds{oversized: 2}, Counts: Counts{oversized: 2}},
		},
		{
			name: "counter changed alone passes",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 5},
				Counts: Counts{unknown: 4}, BaseCounts: Counts{unknown: 5},
			},
		},
		{
			name: "bound changed alone passes",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 4}, Counts: Counts{unknown: 4},
			},
		},
		{
			name: "counter edited but agreeing, with its bound, passes",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 4},
				Counts: Counts{unknown: 4}, BaseCounts: Counts{unknown: 4},
			},
		},
		{
			name: "counter redefined with its bound fails",
			change: Change{
				Base: Bounds{unknown: 5}, Head: Bounds{unknown: 2},
				Counts: Counts{unknown: 2}, BaseCounts: Counts{unknown: 5},
			},
			want: []Finding{{
				Ratchet: unknown, Problem: Redefined, Count: 2, BaseCount: 5, Bound: 2, BaseBound: 5,
			}},
		},
		{
			name: "findings sort by ratchet, then problem",
			change: Change{
				Base:   Bounds{"b": 1, "a": 1},
				Head:   Bounds{"b": 2, "a": 1},
				Counts: Counts{"b": 3, "a": 2},
			},
			want: []Finding{
				{Ratchet: "a", Problem: Exceeded, Count: 2, Bound: 1},
				{Ratchet: "b", Problem: Exceeded, Count: 3, Bound: 2},
				{Ratchet: "b", Problem: Raised, Bound: 2, BaseBound: 1},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Judge(tt.change); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Judge() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestTighten(t *testing.T) {
	t.Parallel()

	got := Tighten(
		Bounds{falls: 5, rises: 3, same: 2, "gone": 9},
		Counts{falls: 4, rises: 4, same: 2, "new": 7},
	)
	want := Bounds{falls: 4, rises: 3, same: 2, "new": 7}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Tighten() = %v, want %v", got, want)
	}
}

func TestTightenThenJudge(t *testing.T) {
	t.Parallel()

	// What the writer writes always passes, unless a count rose.
	base := Bounds{unknown: 5}
	counts := Counts{unknown: 3}

	if f := Judge(Change{Base: base, Head: Tighten(base, counts), Counts: counts}); len(f) != 0 {
		t.Errorf("Judge(Tighten()) = %+v, want none", f)
	}

	counts = Counts{unknown: 6}

	f := Judge(Change{Base: base, Head: Tighten(base, counts), Counts: counts})
	if len(f) != 1 || f[0].Problem != Exceeded {
		t.Errorf("Judge(Tighten()) after a rise = %+v, want one Exceeded", f)
	}
}

func TestFindingString(t *testing.T) {
	t.Parallel()

	for _, f := range []Finding{
		{Ratchet: "r", Problem: Exceeded},
		{Ratchet: "r", Problem: Raised},
		{Ratchet: "r", Problem: Unbounded},
		{Ratchet: "r", Problem: Redefined},
		{Ratchet: "r"},
	} {
		if s := f.String(); !strings.HasPrefix(s, "r: ") {
			t.Errorf("Finding%+v.String() = %q, want it to name the ratchet", f, s)
		}
	}
}
