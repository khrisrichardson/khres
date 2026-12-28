// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	// itemA, itemB and itemC are items of the tests' collection, each a file.
	itemA = "a.yaml"
	itemB = "b.yaml"
	itemC = "c.yaml"
	// shared is a file an item may read beside its own.
	shared = "shared.txt"
)

// reading returns the items of a collection, each of keys reading its own file.
func reading(keys ...string) map[string][]string {
	items := map[string][]string{}
	for _, key := range keys {
		items[key] = []string{key}
	}

	return items
}

// A change affects the items there are after it that are new, read other files
// than before or read a file it changes, and never one it removed, which dagger
// check would not find. It affects every item when it affects all that are
// left, and none when none are.
func TestAffectedItems(t *testing.T) {
	readsShared := map[string][]string{itemA: {itemA, shared}, itemB: {itemB}}

	for _, c := range []struct {
		name          string
		from, to      tree.Files
		before, after map[string][]string
		keys          []string
		patterns      []string
		every         bool
	}{
		{
			"one removed",
			tree.Files{itemA: "1", itemB: "1", itemC: "1"},
			tree.Files{itemB: "1", itemC: "1"},
			reading(itemA, itemB, itemC),
			reading(itemB, itemC),
			nil, nil, false,
		},
		{
			"the last removed",
			tree.Files{itemA: "1"},
			tree.Files{},
			reading(itemA),
			nil, nil, nil, false,
		},
		{
			"none before or after", tree.Files{shared: "1"}, tree.Files{}, nil, nil, nil, nil, false,
		},
		{
			"one removed and another edited",
			tree.Files{itemA: "1", itemB: "1", itemC: "1"},
			tree.Files{itemB: "2", itemC: "1"},
			reading(itemA, itemB, itemC),
			reading(itemB, itemC),
			[]string{itemB},
			[]string{itemB, itemB},
			false,
		},
		{
			"one removed and every other edited",
			tree.Files{itemA: "1", itemB: "1"},
			tree.Files{itemB: "2"},
			reading(itemA, itemB),
			reading(itemB),
			[]string{itemB},
			[]string{itemB, itemB},
			true,
		},
		{
			"one renamed",
			tree.Files{itemA: "1", itemB: "1"},
			tree.Files{itemC: "1", itemB: "1"},
			reading(itemA, itemB),
			reading(itemC, itemB),
			[]string{itemC},
			[]string{itemC},
			false,
		},
		{
			"a removed file another item reads",
			tree.Files{itemA: "1", itemB: "1", shared: "1"},
			tree.Files{itemA: "1", itemB: "1"},
			readsShared,
			readsShared,
			[]string{itemA},
			[]string{itemA, shared, itemA, shared},
			false,
		},
		{
			"a removed item another item read",
			tree.Files{itemA: "1", itemB: "1", itemC: "1"},
			tree.Files{itemB: "1", itemC: "1"},
			map[string][]string{itemA: {itemA}, itemB: {itemA, itemB}, itemC: {itemC}},
			reading(itemB, itemC),
			[]string{itemB},
			[]string{itemA, itemB, itemB},
			false,
		},
		{
			"one a setting leaves out no longer",
			tree.Files{itemA: "1", itemB: "1", shared: "1"},
			tree.Files{itemA: "1", itemB: "1", shared: "2"},
			reading(itemA),
			reading(itemA, itemB),
			[]string{itemB},
			[]string{itemB},
			false,
		},
		{
			"nothing changed",
			tree.Files{itemA: "1"},
			tree.Files{itemA: "1"},
			reading(itemA), reading(itemA), nil, nil, false,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			change := tree.Diff{From: c.from, To: c.to}

			keys, patterns, every, err := affectedItems(t.Context(), c.before, c.after,
				func(ctx context.Context, patterns []string) (bool, error) {
					changed, err := change.Changed(ctx, patterns, nil)

					return len(changed) > 0, err
				})
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(keys, c.keys) || !slices.Equal(patterns, c.patterns) ||
				every != c.every {
				t.Errorf("affectedItems = %q, %q, %v, want %q, %q, %v",
					keys, patterns, every, c.keys, c.patterns, c.every)
			}
		})
	}
}

// A failure to tell whether the change touches an item's files is an error,
// not an item left out.
func TestAffectedItemsFails(t *testing.T) {
	broken := errors.New("broken")

	keys, _, every, err := affectedItems(t.Context(), reading(itemA), reading(itemA),
		func(context.Context, []string) (bool, error) { return false, broken })
	if !errors.Is(err, broken) || len(keys) > 0 || every {
		t.Errorf("affectedItems = %q, %v, %v, want %v", keys, every, err, broken)
	}
}
