// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"slices"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/transform/marked"
)

// foundPins returns what a lookup found of each of before, a workspace's marked
// pins. after are the same pins as the pin transformers left them, results what the
// transformers reported, held the moves a signature rule rejects, and unchecked why
// those rules could not be asked, or nil.
func foundPins(
	before, after []marked.Pin, results []engineResult, held []heldPin, unchecked error,
) ([]pinsreport.Found, error) {
	if len(before) != len(after) {
		return nil, fmt.Errorf("the pin transformers left %d of %d marked pins", len(after),
			len(before))
	}

	reported := map[khrespins.Source][]engineResult{}

	for i := range results {
		// A setter that names no source names no marked pin's either.
		if source, ok := lookedUpAt(results[i].Setter); ok {
			reported[source] = append(reported[source], results[i])
		}
	}

	found := make([]pinsreport.Found, len(before))

	for i := range before {
		was, is := &before[i], &after[i]
		if was.File != is.File || was.Line != is.Line || was.Purl != is.Purl {
			return nil, fmt.Errorf("the pin transformers left %s, line %d, where %s, line %d, was",
				is.File, is.Line, was.File, was.Line)
		}

		setter := was.Setter()

		var of []engineResult
		if source, ok := lookedUpAt(setter); ok {
			of = reported[source]
		}

		switch file, isFile := khrespins.SetterFile(setter); {
		case setter == "":
			found[i].Why = "it has no setter, so nothing looks it up"
		case isFile:
			found[i].State, found[i].Why = pinsreport.Follows, "it is written from "+file
		case was.Value() != is.Value():
			found[i] = movedPin(is, resultIn(of, was.File), held, unchecked)
		default:
			found[i] = keptPin(was, resultIn(of, was.File))
		}

		found[i].Pin = was.Pin
	}

	return found, nil
}

// lookedUpAt returns the source and the policy a setter's pin is looked up by, and
// false for a setter that names none. A release's files are a source each.
func lookedUpAt(setter string) (khrespins.Source, bool) {
	source, err := khrespins.SourceOf(setter)
	if err != nil {
		return source, false
	}

	source.Purl, err = khrespins.Purl(setter)

	return source, err == nil
}

// resultIn returns which of results, those of one source, is about its pin in file:
// the one that moved the pins of that file, or one about every pin of the source. A
// source with only results that moved pins of other files gives the first of those,
// without a reason to move this one. It is nil when there are none.
func resultIn(results []engineResult, file string) *engineResult {
	for _, in := range []string{file, ""} {
		for i := range results {
			if results[i].File == in {
				return &results[i]
			}
		}
	}

	if len(results) == 0 {
		return nil
	}

	other := results[0]
	other.Reason = reasonCurrent

	return &other
}

// movedPin returns what was found of a pin the transformers moved to is, as r says,
// or that a signature rule holds.
func movedPin(
	is *marked.Pin, r *engineResult, held []heldPin, unchecked error,
) pinsreport.Found {
	if unchecked != nil {
		return pinsreport.Found{Why: fmt.Sprintf("whether %s may replace it is unknown: %v",
			is.Version, unchecked)}
	}

	f := pinsreport.Found{State: pinsreport.Moves, To: is.Pin}
	if r != nil {
		f.Why, f.Newer, f.Fixes = r.Detail, r.Young, r.Reason == reasonVulnerability
	}

	setter := is.Setter()

	i := slices.IndexFunc(held, func(h heldPin) bool {
		return samePin(h.Setter, setter) || samePin(setter, h.Setter)
	})
	if i >= 0 {
		f.State, f.Why = pinsreport.Held, "its signature rule rejects it: "+held[i].Reason
	}

	return f
}

// keptPin returns what was found of a pin the transformers left at was, as r says.
func keptPin(was *marked.Pin, r *engineResult) pinsreport.Found {
	if r == nil {
		return pinsreport.Found{Why: "no pin transformer reported it"}
	}

	young := pinsreport.Found{
		State: pinsreport.Held, To: was.Pin, Published: r.Published, Why: r.Detail,
	}
	young.To.Version, young.To.Digest = r.Young, ""

	switch r.Reason {
	case reasonHeldFloor, reasonHeldUndated:
		return young
	case reasonCurrent:
		if r.Young != "" && r.Young != was.Version {
			return young
		}

		return pinsreport.Found{State: pinsreport.Current, Why: r.Detail}
	case reasonNewest, reasonFloor, reasonVulnerability, reasonFollows:
		if !r.Failed || r.Version == was.Version {
			// Another line of its file moved, and this one was there already.
			return pinsreport.Found{State: pinsreport.Current}
		}

		stopped := pinsreport.Found{
			State: pinsreport.Held, To: was.Pin, Newer: r.Young, Fixes: r.Reason == reasonVulnerability,
			Why: "the lookup of other pins failed, so this one was not moved",
		}
		stopped.To.Version, stopped.To.Digest = r.Version, ""

		return stopped
	case reasonUnreadable:
		return pinsreport.Found{Why: r.Detail}
	default:
		return pinsreport.Found{Why: fmt.Sprintf("its pin transformer gave a reason no one knows, %q",
			r.Reason)}
	}
}
