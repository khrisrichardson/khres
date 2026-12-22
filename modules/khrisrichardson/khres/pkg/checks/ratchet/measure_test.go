// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ratchet

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// glob counts the files that match its pattern.
type glob string

func (g glob) Count(ctx context.Context, t tree.Tree) (int, error) {
	names, err := t.Glob(ctx, string(g))

	return len(names), err
}

// broken fails to count.
type broken struct{}

var errBroken = errors.New("broken")

func (broken) Count(context.Context, tree.Tree) (int, error) { return 0, errBroken }

func TestMeasure(t *testing.T) {
	files := tree.Files{"a.go": "", "b.go": "", "c.md": ""}
	base, head := Bounds{unknown: 3}, Bounds{unknown: 3, oversized: 1}
	counters := Counters{unknown: glob("*.go"), oversized: glob("*.md"), same: glob("*")}
	baseCounters := Counters{unknown: glob("*"), same: broken{}}

	got, err := Measure(context.Background(), files, base, head, counters, baseCounters,
		[]string{unknown, oversized})
	if err != nil {
		t.Fatal(err)
	}

	want := Change{
		Base:       base,
		Head:       head,
		Counts:     Counts{unknown: 2, oversized: 1, same: 3},
		BaseCounts: Counts{unknown: 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Measure = %+v, want %+v", got, want)
	}
}

func TestMeasureNothingEdited(t *testing.T) {
	got, err := Measure(context.Background(), tree.Files{}, nil, nil,
		Counters{unknown: glob("*")}, Counters{unknown: broken{}}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.BaseCounts) != 0 {
		t.Errorf("BaseCounts = %v, want none", got.BaseCounts)
	}
}

func TestMeasureErrors(t *testing.T) {
	tests := []struct {
		name                   string
		counters, baseCounters Counters
		edited                 []string
	}{
		{name: "counter fails", counters: Counters{unknown: broken{}}},
		{name: "empty name", counters: Counters{"": glob("*")}},
		{
			name:         "base counter fails",
			counters:     Counters{unknown: glob("*")},
			baseCounters: Counters{unknown: broken{}},
			edited:       []string{unknown},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Measure(context.Background(), tree.Files{}, nil, nil,
				tt.counters, tt.baseCounters, tt.edited)
			if err == nil {
				t.Error("Measure succeeded, want an error")
			}
		})
	}
}
