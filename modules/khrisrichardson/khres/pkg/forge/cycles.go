// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package forge

import (
	"maps"
	"slices"
)

// cycles returns the sets of open issues in byID that wait on each other: the
// strongly connected components, by Tarjan's algorithm, of the graph from each
// open issue to its open blockers, keeping a component of two or more issues,
// or of one that blocks itself. Each cycle is in order, and the cycles are
// ordered by their first issue.
func cycles(byID map[ID]Issue) [][]ID {
	t := tarjan{byID: byID, index: map[ID]int{}, low: map[ID]int{}, on: map[ID]bool{}}

	for _, k := range slices.SortedFunc(maps.Keys(byID), compare) {
		if _, seen := t.index[k]; !seen && byID[k].Open {
			t.visit(k)
		}
	}

	slices.SortFunc(t.found, func(a, b []ID) int { return compare(a[0], b[0]) })

	return t.found
}

// tarjan is the state of one run of Tarjan's algorithm.
type tarjan struct {
	byID  map[ID]Issue
	index map[ID]int
	low   map[ID]int
	on    map[ID]bool
	stack []ID
	next  int
	found [][]ID
}

// visit numbers k, follows its open blockers, and pops a component when k is
// its root.
func (t *tarjan) visit(k ID) {
	t.index[k], t.low[k] = t.next, t.next
	t.next++
	t.stack = append(t.stack, k)
	t.on[k] = true

	self := false

	for _, w := range t.byID[k].Blockers {
		blocker, known := t.byID[w]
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

	var component []ID

	for {
		w := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.on[w] = false
		component = append(component, w)

		if w == k {
			break
		}
	}

	if len(component) > 1 || self {
		sortIDs(component)
		t.found = append(t.found, component)
	}
}
