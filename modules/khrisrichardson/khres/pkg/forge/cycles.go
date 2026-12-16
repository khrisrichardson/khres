// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package forge

import (
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/reference"
)

// cycles returns the sets of open issues in byKey that wait on each other: the
// strongly connected components, by Tarjan's algorithm, of the graph from each
// open issue to its open blockers, keeping a component of two or more issues,
// or of one that blocks itself. Each cycle is in order, and the cycles are
// ordered by their first issue.
func cycles(byKey map[string]Issue) [][]reference.Reference {
	t := tarjan{byKey: byKey, index: map[string]int{}, low: map[string]int{}, on: map[string]bool{}}

	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range byKey {
			if !yield(k) {
				return
			}
		}
	}) {
		if _, seen := t.index[k]; !seen && byKey[k].Open {
			t.visit(k)
		}
	}

	slices.SortFunc(t.found, func(a, b []reference.Reference) int { return compare(&a[0], &b[0]) })

	return t.found
}

// tarjan is the state of one run of Tarjan's algorithm.
type tarjan struct {
	byKey map[string]Issue
	index map[string]int
	low   map[string]int
	on    map[string]bool
	stack []string
	next  int
	found [][]reference.Reference
}

// visit numbers k, follows its open blockers, and pops a component when k is
// its root.
func (t *tarjan) visit(k string) {
	t.index[k], t.low[k] = t.next, t.next
	t.next++
	t.stack = append(t.stack, k)
	t.on[k] = true

	self := false

	for _, b := range t.byKey[k].Blockers {
		w := key(&b)

		blocker, known := t.byKey[w]
		if !known || !blocker.Open {
			continue
		}

		self = self || w == k

		if _, seen := t.index[w]; !seen {
			t.visit(w)
			t.low[k] = min(t.low[k], t.low[w])
		} else if t.on[w] {
			t.low[k] = min(t.low[k], t.index[w])
		}
	}

	if t.low[k] != t.index[k] {
		return
	}

	var component []reference.Reference

	for {
		w := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.on[w] = false
		component = append(component, t.byKey[w].ID)

		if w == k {
			break
		}
	}

	if len(component) > 1 || self {
		sortReferences(component)
		t.found = append(t.found, component)
	}
}
