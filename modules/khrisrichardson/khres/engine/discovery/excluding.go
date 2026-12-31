// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// excluding returns d reading, beside its own files, those of the stand-ins of
// r it excludes, and finding, of what it finds, what lies at or under none of
// theirs: each pattern Find returns, and each item, by its key, Items returns.
func excluding(base *Discovery, r map[string]Discovery) Discovery {
	d := *base

	var excluded []Discovery

	missing := []string{}

	for _, s := range d.Excluding {
		e, ok := r[s]
		if !ok {
			missing = append(missing, s)

			continue
		}

		excluded = append(excluded, e)
		d.From = append(slices.Clone(d.From), e.From...)
		d.Within = append(slices.Clone(d.Within), e.Within...)
	}

	slices.Sort(d.From)
	slices.Sort(d.Within)
	d.From, d.Within = slices.Compact(d.From), slices.Compact(d.Within)

	// out returns the patterns the excluded stand-ins find in source.
	out := func(ctx context.Context, source tree.Tree) ([]string, error) {
		if len(missing) > 0 {
			return nil, fmt.Errorf("discovery: %s excludes %s, registered by no package",
				d.StandsIn, strings.Join(missing, ", "))
		}

		var patterns []string

		for i := range excluded {
			found, err := excluded[i].Find(ctx, source)
			if err != nil {
				return nil, err
			}

			patterns = append(patterns, found...)
		}

		return patterns, nil
	}

	if d.Items != nil {
		d.Items = itemsExcluding(d.Items, out)
		d.Find = every(d.Items)

		return d
	}

	d.Find = findExcluding(d.Find, out)

	return d
}

// itemsExcluding returns items with each item whose key lies at or under a
// pattern out finds dropped.
func itemsExcluding(
	items func(ctx context.Context, source tree.Tree) (map[string][]string, error),
	out func(ctx context.Context, source tree.Tree) ([]string, error),
) func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	return func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
		found, err := items(ctx, source)
		if err != nil {
			return nil, err
		}

		drop, err := out(ctx, source)
		if err != nil {
			return nil, err
		}

		for key := range found {
			under, err := tree.AtOrUnder(key, drop)
			if err != nil {
				return nil, err
			}

			if under {
				delete(found, key)
			}
		}

		return found, nil
	}
}

// findExcluding returns find with each pattern that lies at or under a
// pattern out finds dropped.
func findExcluding(
	find, out func(ctx context.Context, source tree.Tree) ([]string, error),
) func(ctx context.Context, source tree.Tree) ([]string, error) {
	return func(ctx context.Context, source tree.Tree) ([]string, error) {
		found, err := find(ctx, source)
		if err != nil {
			return nil, err
		}

		drop, err := out(ctx, source)
		if err != nil {
			return nil, err
		}

		var kept []string

		for _, p := range found {
			under, err := tree.AtOrUnder(tree.Plain(p), drop)
			if err != nil {
				return nil, err
			}

			if !under {
				kept = append(kept, p)
			}
		}

		return kept, nil
	}
}
