// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package forge orders issues by the blockers each one declares, on any forge.
//
// An issue declares its blockers in one line of its body, in the reference
// grammar of package reference:
//
//	blocked-by: issue:#250, issue:github.com/owner/name#12, upstream:github.com/dagger/dagger#11072
//
// A reference that leaves the repository out means the issue's own repository.
// The line travels with the issue's text, so it reads the same on every forge,
// whatever links the forge keeps or enforces. Order reports, across the issues
// it is given, which are ready, which wait and on what, and every cycle.
package forge

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/reference"
)

// Field opens the line that declares an issue's blockers.
const Field = "blocked-by:"

// ErrTwoLines is returned for a body that declares its blockers on more than one
// line, since a reader could take either as the whole list.
var ErrTwoLines = errors.New("blockers declared on more than one line")

// BlockedBy returns the blockers body declares, each with its repository filled
// in from repository, the repository of the issue body belongs to. A body with
// no blocked-by line declares none. An entry that isn't an issue or upstream
// reference, or that breaks the grammar, is an error.
func BlockedBy(body, repository string) ([]reference.Reference, error) {
	var (
		line  string
		found bool
	)

	for l := range strings.Lines(body) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), Field)
		if !ok {
			continue
		}

		if found {
			return nil, ErrTwoLines
		}

		line, found = rest, true
	}

	var blockers []reference.Reference

	for entry := range strings.SplitSeq(line, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		r, err := reference.Parse(entry)
		if err != nil {
			return nil, fmt.Errorf("blocker %q: %w", entry, err)
		}

		if r.Kind != reference.Issue && r.Kind != reference.Upstream {
			return nil, fmt.Errorf("blocker %q: a %s reference names no issue", entry, r.Kind)
		}

		blockers = append(blockers, r.In(repository))
	}

	return blockers, nil
}

// Issue is one issue as Order reads it.
type Issue struct {
	// ID names the issue, with its repository.
	ID reference.Reference
	// Open reports whether the issue is still open.
	Open bool
	// Blockers are the issues it declares it waits on, as BlockedBy returns them.
	Blockers []reference.Reference
}

// Wait is an open issue and the blockers it still waits on.
type Wait struct {
	ID reference.Reference
	// On are its blockers that are open, or that Order was not given, in order.
	On []reference.Reference
}

// Report is what Order finds.
type Report struct {
	// Ready are the open issues with no open blocker, in order.
	Ready []reference.Reference
	// Waiting are the open issues with at least one open blocker, in order.
	Waiting []Wait
	// Unknown are blockers that name no issue Order was given. Each counts as
	// open, since the report can't tell, so whatever it blocks waits.
	Unknown []reference.Reference
	// Cycles are the sets of open issues that wait on each other, each in
	// order, so none of them can ever become ready.
	Cycles [][]reference.Reference
}

// Order reports which of issues are ready, which wait and on what, and the
// cycles among them. Issues are ordered by repository, then by number where
// their anchors are numbers.
func Order(issues []Issue) Report {
	byKey := map[string]Issue{}
	for k := range issues {
		byKey[key(&issues[k].ID)] = issues[k]
	}

	var (
		report  Report
		unknown = map[string]reference.Reference{}
	)

	ordered := sorted(issues)
	for k := range ordered {
		i := &ordered[k]
		if !i.Open {
			continue
		}

		var on []reference.Reference

		for _, b := range i.Blockers {
			blocker, known := byKey[key(&b)]
			if !known {
				unknown[key(&b)] = b
			}

			if !known || blocker.Open {
				on = append(on, b)
			}
		}

		if len(on) == 0 {
			report.Ready = append(report.Ready, i.ID)

			continue
		}

		sortReferences(on)
		report.Waiting = append(report.Waiting, Wait{ID: i.ID, On: on})
	}

	report.Unknown = slices.Collect(maps.Values(unknown))
	sortReferences(report.Unknown)
	report.Cycles = cycles(byKey)

	return report
}

// key names an issue whatever stamp a reference to it carries.
func key(r *reference.Reference) string {
	unstamped := *r
	unstamped.Stamp = reference.Stamp{}

	return unstamped.String()
}

// sorted returns issues in order.
func sorted(issues []Issue) []Issue {
	out := slices.Clone(issues)
	slices.SortFunc(out, func(a, b Issue) int { return compare(&a.ID, &b.ID) })

	return out
}

// compare orders references by repository, then by anchor, numerically where
// both anchors are numbers, so #99 comes before #100.
func compare(a, b *reference.Reference) int {
	if c := cmp.Compare(a.Repository, b.Repository); c != 0 {
		return c
	}

	x, errX := strconv.Atoi(a.Anchor)
	y, errY := strconv.Atoi(b.Anchor)

	if errX == nil && errY == nil {
		return cmp.Compare(x, y)
	}

	return cmp.Compare(a.Anchor, b.Anchor)
}

// sortReferences sorts references by compare, in place.
func sortReferences(references []reference.Reference) {
	sort.Slice(references, func(i, j int) bool {
		return compare(&references[i], &references[j]) < 0
	})
}
