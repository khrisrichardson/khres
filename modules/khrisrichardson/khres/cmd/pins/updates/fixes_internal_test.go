// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// affected returns one vulnerability for each of releases whose version is in vulnerable.
func affected(releases []Release, vulnerable []string) map[Release][]string {
	known := map[Release][]string{}

	for _, r := range releases {
		if slices.Contains(vulnerable, r.Version) {
			known[r] = []string{"GHSA-1"}
		}
	}

	return known
}

// TestTakeFixes checks that a pin takes a release before its age only to clear a known
// vulnerability the newest release does not have, and then the oldest that does.
func TestTakeFixes(t *testing.T) {
	const at, old, mid, last = "1.0.0", "1.0.1", "1.0.2", "1.0.3"

	young := []string{mid, last}

	for name, c := range map[string]struct {
		moves             string
		young, vulnerable []string
		to, newer         string
	}{
		"nothing known": {young: young},
		"nothing young": {vulnerable: []string{at}},
		"the oldest that fixes it": {
			young: young, vulnerable: []string{at}, to: mid, newer: last,
		},
		"only the newest fixes it":         {young: young, vulnerable: []string{at, mid}, to: last},
		"no release fixes it":              {young: young, vulnerable: []string{at, mid, last}},
		"the release it moves to fixes it": {moves: old, young: young, vulnerable: []string{at}},
		"the release it moves to has it": {
			moves: old, young: young, vulnerable: []string{at, old}, to: mid, newer: last,
		},
	} {
		t.Run(name, func(t *testing.T) {
			pin := func(version string) marker.Pin {
				return marker.Pin{Purl: "pkg:npm/widget", Version: version}
			}
			was := pinsreport.Found{Pin: pin(at), State: pinsreport.Held}

			if c.moves != "" {
				was.State, was.To = pinsreport.Moves, pin(c.moves)
			}

			for _, version := range c.young {
				was.Young = append(was.Young, pin(version))
			}

			found := []pinsreport.Found{was}

			err := TakeFixes(t.Context(), found,
				func(_ context.Context, of []Release) (map[Release][]string, error) {
					return affected(of, c.vulnerable), nil
				})
			if err != nil {
				t.Fatal(err)
			}

			want := was
			if c.to != "" {
				want.State, want.Fixes, want.To, want.Newer = pinsreport.Moves, true, pin(c.to), c.newer
			}

			f := &found[0]
			if f.State != want.State || f.To != want.To || f.Fixes != want.Fixes || f.Newer != want.Newer {
				t.Errorf("found %+v, want %+v", f, want)
			}
		})
	}
}

// TestTakeFixes_Unknown checks that a pin waits when nobody can say what a release fixes,
// and that the lookup is told.
func TestTakeFixes_Unknown(t *testing.T) {
	const crate = "pkg:cargo/widget"

	found := []pinsreport.Found{{
		Pin: marker.Pin{Purl: crate, Version: "1.0.0"}, State: pinsreport.Held,
		Young: []marker.Pin{{Purl: crate, Version: "1.0.1"}},
	}}

	err := TakeFixes(t.Context(), found,
		func(context.Context, []Release) (map[Release][]string, error) {
			return nil, errors.New("refused")
		})
	if err == nil || found[0].State != pinsreport.Held {
		t.Errorf("found %+v, %v; want it held, and an error", found[0], err)
	}
}
