// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// choose reports whether of, the pins of source e is about, move to one of offers, what
// e offers them, and sets the one they move to as e's. That is the newest that the
// update policy allows and that is not too new, once its source confirms it. Each newer
// one is held, by which rule and why.
func (r *Result) choose(
	ctx context.Context, source tree.Tree, e *entry, offers []update, of []marker.Pin,
	ask *Lookups,
) (bool, error) {
	outside := func(string) string { return "" }
	if ask.Outside != nil {
		outside = ask.Outside(of)
	}

	if len(offers) > 1 {
		if outside == nil {
			r.unjudged(e, fmt.Sprintf("the report offers %s, and something other than the "+
				"update policy, as a Transformer of its own, says which it may move to", named(offers)))

			return false, nil
		}

		compare, err := orderOf(ctx, source, of)
		if err != nil {
			return false, err
		}

		if err := newestFirst(offers, compare); err != nil {
			r.refuse(of, RuleOrder, fmt.Sprintf("which of %s, which the report offers, is the newest "+
				"is unknown: %v: move the pin by hand", named(offers), err))

			return false, nil
		}
	}

	for i := range offers {
		e.offered = &offers[i]

		// A commit alone is no version: its source says which it is of.
		if outside != nil && of[0].Digest != of[0].Version {
			if why := outside(e.offered.NewValue); why != "" {
				r.Held = append(r.Held, refusals(of, RulePolicy, e.offered.NewValue+" waits: "+why)...)

				continue
			}
		}

		if moves, waits, err := r.lookUp(ctx, source, e, of, ask); err != nil || !waits {
			return moves, err
		}
	}

	return false, nil
}

// newestFirst sorts offers by compare, the newest first. Its error is why two of them
// have no order.
func newestFirst(offers []update, compare compareVersions) error {
	var wrong error

	slices.SortStableFunc(offers, func(a, b update) int {
		order, err := compare(b.NewValue, a.NewValue)
		if err != nil {
			wrong = err
		}

		return order
	})

	return wrong
}

// named names the versions of offers.
func named(offers []update) string {
	versions := make([]string, len(offers))
	for i := range offers {
		versions[i] = offers[i].NewValue
	}

	return strings.Join(versions, ", ")
}
