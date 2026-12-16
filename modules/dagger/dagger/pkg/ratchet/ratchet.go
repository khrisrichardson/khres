// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package ratchet holds a count that may only fall. A ratchet is a counter,
// code that counts something in a tree such as unknown values or oversized
// files, and a bound: the most the count may be. A change may lower a bound,
// never raise it, and the count may never exceed it, so a backlog that can't be
// fixed at once can only shrink.
//
// Bounds are data written by one writer, Tighten, which lowers each bound to
// its count; a staleness check of that writer keeps the bounds tight, so a
// count that falls takes its bound with it.
//
// A change that edits a counter is judged by the counter it brings, not the
// one it replaces, and must not move that counter's bound in the same change
// when the two counters disagree on the tree: otherwise a change could
// redefine what it is measured by and lower the bar to pass, or be measured by
// the old counter and fail every change after it.
package ratchet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Bounds are the most each ratchet's count may be, by ratchet name.
type Bounds map[string]int

// Counts are what each ratchet's counter found, by ratchet name.
type Counts map[string]int

// Problem says why a change fails a ratchet.
type Problem int

const (
	// Exceeded is a count above its bound.
	Exceeded Problem = iota + 1
	// Raised is a bound higher than the base's.
	Raised
	// Unbounded is a count with no bound.
	Unbounded
	// Redefined is a counter changed, disagreeing with the old one, in the same
	// change as its bound.
	Redefined
)

// Finding is one ratchet a change fails.
type Finding struct {
	Ratchet string
	Problem Problem
	// Count, Bound and BaseBound are the values the finding compares; for
	// Redefined, BaseCount is what the base's counter found in the same tree.
	Count, Bound, BaseBound, BaseCount int
}

func (f Finding) String() string {
	switch f.Problem {
	case Exceeded:
		return fmt.Sprintf("%s: %d found, more than the bound of %d",
			f.Ratchet, f.Count, f.Bound)
	case Raised:
		return fmt.Sprintf("%s: bound raised from %d to %d; a bound only falls",
			f.Ratchet, f.BaseBound, f.Bound)
	case Unbounded:
		return fmt.Sprintf("%s: %d found, and no bound; run the bounds writer",
			f.Ratchet, f.Count)
	case Redefined:
		return fmt.Sprintf("%s: the counter changed (%d found, %d by the base's counter) "+
			"in the same change as its bound (%d to %d); change one, then the other",
			f.Ratchet, f.Count, f.BaseCount, f.BaseBound, f.Bound)
	default:
		return fmt.Sprintf("%s: problem %d", f.Ratchet, f.Problem)
	}
}

// Change is what Judge needs to know of a change.
type Change struct {
	// Base and Head are the bounds before and after the change.
	Base, Head Bounds
	// Counts are what the change's own counters found in its tree.
	Counts Counts
	// BaseCounts are what the base's counters found in the same tree, for each
	// ratchet whose counter the change edits; a ratchet whose counter it leaves
	// alone is absent.
	BaseCounts Counts
}

// Judge returns every ratchet c fails, sorted by ratchet name. A ratchet
// added by the change has no base bound, so its first bound is not a raise.
func Judge(c Change) []Finding {
	var findings []Finding

	for name, count := range c.Counts {
		bound, ok := c.Head[name]
		if !ok {
			findings = append(findings,
				Finding{Ratchet: name, Problem: Unbounded, Count: count})

			continue
		}

		if count > bound {
			findings = append(findings,
				Finding{Ratchet: name, Problem: Exceeded, Count: count, Bound: bound})
		}
	}

	for name, bound := range c.Head {
		base, ok := c.Base[name]
		if !ok {
			continue
		}

		if bound > base {
			findings = append(findings,
				Finding{Ratchet: name, Problem: Raised, Bound: bound, BaseBound: base})
		}

		baseCount, edited := c.BaseCounts[name]
		if edited && bound != base && baseCount != c.Counts[name] {
			findings = append(findings, Finding{
				Ratchet: name, Problem: Redefined,
				Count: c.Counts[name], BaseCount: baseCount, Bound: bound, BaseBound: base,
			})
		}
	}

	slices.SortFunc(findings, func(a, b Finding) int {
		return cmp.Or(strings.Compare(a.Ratchet, b.Ratchet), cmp.Compare(a.Problem, b.Problem))
	})

	return findings
}

// Tighten returns the bounds the writer writes: each count's bound lowered to
// the count, never raised, a new ratchet bounded at its count, and a ratchet
// no counter reports dropped.
func Tighten(bounds Bounds, counts Counts) Bounds {
	tight := Bounds{}

	for name, count := range counts {
		bound, ok := bounds[name]
		if !ok || count < bound {
			bound = count
		}

		tight[name] = bound
	}

	return tight
}
