// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ratchet

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Counter counts something in a tree, such as unknown values or oversized
// files: a ratchet's instrument.
type Counter interface {
	Count(ctx context.Context, t tree.Tree) (int, error)
}

// Counters are each ratchet's counter, by ratchet name.
type Counters map[string]Counter

// Measure returns the change Judge decides on, the pre-flight of a change:
// the bounds before and after it, what the change's own counters find in its
// tree, and, for each ratchet whose counter the change edits, what the base's
// counter finds in the same tree, so a change that redefines its instrument
// cannot move the bound it is measured against in the same step.
func Measure(
	ctx context.Context, t tree.Tree,
	base, head Bounds, counters, baseCounters Counters, edited []string,
) (Change, error) {
	names := make([]string, 0, len(counters))
	for name := range counters {
		names = append(names, name)
	}

	counts, err := count(ctx, t, counters, names)
	if err != nil {
		return Change{}, err
	}

	baseCounts, err := count(ctx, t, baseCounters, edited)
	if err != nil {
		return Change{}, fmt.Errorf("base: %w", err)
	}

	return Change{Base: base, Head: head, Counts: counts, BaseCounts: baseCounts}, nil
}

// count returns what the counter of each ratchet of names finds in t. A name
// counters lacks is a ratchet new with the change, which the base has no
// counter for, so it is left out.
func count(ctx context.Context, t tree.Tree, counters Counters, names []string) (Counts, error) {
	counts := Counts{}

	for _, name := range names {
		c, ok := counters[name]
		if !ok {
			continue
		}

		if name == "" {
			return nil, errEmptyName
		}

		n, err := c.Count(ctx, t)
		if err != nil {
			return nil, fmt.Errorf("count %s: %w", name, err)
		}

		counts[name] = n
	}

	return counts, nil
}
