// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package forge orders issues by the blockers each one declares, on any forge.
//
// An issue declares its blockers in one line of its body, each as ParseID reads
// it:
//
//	blocked-by: #250, owner/name#12, https://github.com/dagger/dagger/issues/11072
//
// One that names no repository is an issue of the same repository.
// The line travels with the issue's text, so it reads the same on every forge,
// whatever links the forge keeps or enforces. Order reports, across the issues
// it is given, which are ready, which wait and on what, and every cycle.
package forge

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Field opens the line that declares an issue's blockers.
const Field = "blocked-by:"

// ErrTwoLines is returned for a body that declares its blockers on more than one
// line, since a reader could take either as the whole list.
var ErrTwoLines = errors.New("blockers declared on more than one line")

// BlockedBy returns the blockers body declares, each with its repository filled
// in from repository, the repository of the issue body belongs to. A body with
// no blocked-by line declares none. An entry that names no issue is an error.
func BlockedBy(body, repository string) ([]ID, error) {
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

	var blockers []ID

	for entry := range strings.SplitSeq(line, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		id, err := ParseID(entry, repository)
		if err != nil {
			return nil, fmt.Errorf("blocker: %w", err)
		}

		blockers = append(blockers, id)
	}

	return blockers, nil
}

// Issue is one issue as Order reads it.
type Issue struct {
	// ID names the issue, with its repository.
	ID ID
	// Open reports whether the issue is still open.
	Open bool
	// Blockers are the issues it declares it waits on, as BlockedBy returns them.
	Blockers []ID
}

// Wait is an open issue and the blockers it still waits on.
type Wait struct {
	ID ID
	// On are its blockers that are open, or that Order was not given, in order.
	On []ID
}

// Report is what Order finds.
type Report struct {
	// Ready are the open issues with no open blocker, in order.
	Ready []ID
	// Waiting are the open issues with at least one open blocker, in order.
	Waiting []Wait
	// Unknown are blockers that name no issue Order was given. Each counts as
	// open, since the report can't tell, so whatever it blocks waits.
	Unknown []ID
	// Cycles are the sets of open issues that wait on each other, each in
	// order, so none of them can ever become ready.
	Cycles [][]ID
}

// Order reports which of issues are ready, which wait and on what, and the
// cycles among them. Issues are ordered by repository, then by number where
// their IDs are numbers.
func Order(issues []Issue) Report {
	byID := map[ID]Issue{}
	for k := range issues {
		byID[issues[k].ID] = issues[k]
	}

	var (
		report  Report
		unknown = map[ID]bool{}
	)

	ordered := sorted(issues)
	for k := range ordered {
		i := &ordered[k]
		if !i.Open {
			continue
		}

		var on []ID

		for _, b := range i.Blockers {
			blocker, known := byID[b]
			if !known {
				unknown[b] = true
			}

			if !known || blocker.Open {
				on = append(on, b)
			}
		}

		if len(on) == 0 {
			report.Ready = append(report.Ready, i.ID)

			continue
		}

		sortIDs(on)
		report.Waiting = append(report.Waiting, Wait{ID: i.ID, On: on})
	}

	report.Unknown = slices.Collect(maps.Keys(unknown))
	sortIDs(report.Unknown)
	report.Cycles = cycles(byID)

	return report
}

// sorted returns issues in order.
func sorted(issues []Issue) []Issue {
	out := slices.Clone(issues)
	slices.SortFunc(out, func(a, b Issue) int { return compare(a.ID, b.ID) })

	return out
}

// sortIDs sorts ids by compare, in place.
func sortIDs(ids []ID) { slices.SortFunc(ids, compare) }
