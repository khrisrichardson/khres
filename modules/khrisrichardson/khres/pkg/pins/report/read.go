// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package report

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Read returns what text, a report of the form that Write writes, found of each of pins, in
// their order, and the problems it lists that are about no one pin. A pin that it has no
// entry for is Unreadable. What the report does not hold is not there: which versions the
// release age alone keeps a pin from, but for the newest.
func Read(text string, pins []marker.Pin) (found []Found, problems []string, err error) {
	var d document
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		return nil, nil, fmt.Errorf("read the report: %w", err)
	}

	logged := d.Problems

	var deps []dependency

	for _, repository := range slices.Sorted(maps.Keys(d.Repositories)) {
		of := d.Repositories[repository]
		logged = append(logged, of.Problems...)

		for _, manager := range slices.Sorted(maps.Keys(of.PackageFiles)) {
			for _, file := range of.PackageFiles[manager] {
				deps = append(deps, file.Deps...)
			}
		}
	}

	for _, p := range logged {
		problems = append(problems, p.Message)
	}

	found = make([]Found, len(pins))
	for i := range pins {
		found[i] = Found{Pin: pins[i], Why: "the report has no entry for it"}

		at := slices.IndexFunc(deps, func(d dependency) bool { return d.covers(&pins[i]) })
		if at >= 0 {
			found[i] = deps[at].found(&pins[i])
		}
	}

	return found, problems, nil
}

// covers reports whether d is the entry of p.
func (d *dependency) covers(p *marker.Pin) bool {
	return d.DepName == p.Named() && d.CurrentValue == p.Version &&
		bare(d.CurrentDigest) == p.Digest && (d.DepType == "" || d.DepType == p.File)
}

// found returns what d says of p, one of the pins it covers: what dependencyOf writes, read
// back.
func (d *dependency) found(p *marker.Pin) Found {
	f := Found{Pin: *p, State: Current, Withdrawn: d.Deprecation}

	switch {
	case d.SkipReason != "":
		f.State = Follows
	case len(d.Warnings) > 0:
		f.State = Unreadable

		said := make([]string, len(d.Warnings))
		for i, w := range d.Warnings {
			said[i] = w.Message
		}

		f.Why = strings.Join(said, "; ")
	case len(d.Updates) > 0:
		d.offers(&f)
	}

	return f
}

// offers fills f with the versions d has for its pin. Those not held back come in the order
// they grow, so the last is the one it moves to.
func (d *dependency) offers(f *Found) {
	to := slices.IndexFunc(d.Updates, func(u update) bool { return u.PendingChecks })

	switch to {
	case 0:
		f.State = Held
	case -1:
		f.State, to = Moves, len(d.Updates)-1
	default:
		w := &d.Updates[to]
		f.Waits = &Waits{To: at(&f.Pin, w), Why: strings.Join(w.PrBodyNotes, "; ")}
		f.State, to = Moves, to-1
	}

	for i := range d.Updates[:to] {
		f.Older = append(f.Older, at(&f.Pin, &d.Updates[i]))
	}

	u := &d.Updates[to]
	f.To, f.Published, f.Fixes = at(&f.Pin, u), u.ReleaseTimestamp, u.IsVulnerabilityAlert
	f.Why = strings.Join(u.PrBodyNotes, "; ")

	if len(u.PendingVersions) > 0 {
		f.Newer = u.PendingVersions[0]
	}
}

// at returns p at the version and digest of u.
func at(p *marker.Pin, u *update) marker.Pin {
	to := *p
	to.Version, to.Digest = u.NewValue, bare(u.NewDigest)

	return to
}

// bare returns digest without its algorithm.
func bare(digest string) string {
	if _, hex, ok := strings.Cut(digest, ":"); ok {
		return hex
	}

	return digest
}
