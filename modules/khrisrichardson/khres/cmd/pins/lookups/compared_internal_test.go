// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package lookups

import (
	"strings"
	"testing"

	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

const (
	foundFile = "a/env.yaml"

	foundWas, foundTo, foundYoung = "3.10.3", "3.11.0", "3.12.0"
	foundDown                     = "connection refused"
)

// comparedAt returns the pin on line at version.
func comparedAt(line int, version string) marker.Pin {
	return marker.Pin{File: foundFile, Line: line, Purl: "pkg:npm/prettier", Version: version}
}

// followed returns the lookup called name, which found each pin, in the order of their
// lines, in the state with that index, with version offered where it knows a newer one.
// Applying it leaves the pins at the versions after.
func followed(name, version string, states []pinsreport.State, after ...string) *Followed {
	f := &Followed{Name: name, Found: &LookedUp{}, Applied: &pinsapply.Result{}}

	for i, state := range states {
		found := pinsreport.Found{Pin: comparedAt(i+1, foundWas), State: state}
		if knowsNewer(state) {
			found.To = comparedAt(i+1, version)
		}

		f.Found.Found = append(f.Found.Found, found)
	}

	for i, at := range after {
		f.After = append(f.After, comparedAt(i+1, at))
	}

	return f
}

// Two lookups agree on a pin that following either leaves at one version, whether it is
// the lookup or apply that holds it, and whatever version each offers. A pin that neither
// asks about is one they agree on, whichever says why.
func TestCompareAgrees(t *testing.T) {
	states := []pinsreport.State{
		pinsreport.Current, pinsreport.Moves, pinsreport.Held, pinsreport.Follows,
	}
	one := followed("A", foundTo, states, foundWas, foundTo, foundWas, foundWas)

	states = []pinsreport.State{
		pinsreport.Current, pinsreport.Moves, pinsreport.Moves, pinsreport.Skipped,
	}
	other := followed("B", foundYoung, states, foundWas, foundTo, foundWas, foundWas)

	if got, want := Compare(one, other, nil), "A and B agree on 4 of 4 pins.\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Every way two lookups can differ on a pin is a row that says what each comes to.
func TestCompareDiffers(t *testing.T) {
	const moves, held = pinsreport.Moves, pinsreport.Held

	in := func(states ...pinsreport.State) []pinsreport.State { return states }

	for name, tt := range map[string]struct {
		one, other *Followed
		want       string
	}{
		"version": {
			one:   followed("A", foundTo, in(moves), foundTo),
			other: followed("B", foundYoung, in(moves), foundYoung),
			want:  "| moves to `3.11.0` | moves to `3.12.0` |",
		},
		"one stays": {
			one:   followed("A", foundTo, in(moves), foundTo),
			other: followed("B", foundTo, in(moves), foundWas),
			want:  "| moves to `3.11.0` | stays, with `3.11.0` newer |",
		},
		"one knows of nothing newer": {
			one:   followed("A", foundTo, in(held), foundWas),
			other: followed("B", "", in(pinsreport.Current), foundWas),
			want:  "| stays, with `3.11.0` newer | stays |",
		},
		"neither could look it up": {
			one:   followed("A", "", in(pinsreport.Unreadable), foundWas),
			other: followed("B", "", in(pinsreport.Unreadable), foundWas),
			want:  "| could not be looked up | could not be looked up |",
		},
		"one does not have it": {
			one:   followed("A", "", in(pinsreport.Current), foundWas),
			other: followed("B", "", nil),
			want:  "| stays | does not have it |",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := Compare(tt.one, tt.other, nil)
			if !strings.Contains(got, tt.want) || !strings.Contains(got, "agree on 0 of 1 pins") {
				t.Errorf("got:\n%s\nwant the row %s", got, tt.want)
			}
		})
	}
}

// Each rule whose day has passed is listed last, whether or not the lookups differ.
func TestComparePassed(t *testing.T) {
	one := followed("A", foundTo, []pinsreport.State{pinsreport.Current}, foundWas)
	other := followed("B", foundTo, []pinsreport.State{pinsreport.Current}, foundWas)
	other.Found.Problems = []string{foundDown}

	want := "A and B agree on 1 of 1 pins.\n\nWhat went wrong with B:\n\n- `connection refused`\n" +
		"\nRules of the update policy whose day has passed, to remove:\n\n- `a \\| b`\n- `c`\n"
	if got := Compare(one, other, []string{"a | b", "c"}); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// Pins of one package that differ in one way are one row, which counts them and says why,
// and what went wrong is listed under the lookup's name.
func TestCompareExplains(t *testing.T) {
	states := []pinsreport.State{pinsreport.Moves, pinsreport.Moves, pinsreport.Current}
	one := followed("A", foundTo, states, foundTo, foundTo, foundWas)
	other := followed("B", foundTo, states, foundWas, foundWas, foundWas)

	other.Found.Found[0].Why, other.Found.Found[1].Why = "newest", "newest"
	other.Applied.Refused = []pinsapply.Refusal{{File: foundFile, Line: 1, Message: "un|signed\n`x`"}}
	other.Applied.Held = []pinsapply.Refusal{{File: foundFile, Line: 2, Message: "un|signed\n`x`"}}
	other.Found.Problems, other.Applied.Unjudged = []string{foundDown}, []string{"no answer"}

	want := "A and B agree on 1 of 3 pins.\n\n" +
		"| Package | At | Pins | A | B |\n| :--- | :--- | ---: | :--- | :--- |\n" +
		"| `pkg:npm/prettier` | `3.10.3` | 2 | moves to `3.11.0` | " +
		"stays, with `3.11.0` newer: `newest`; `un\\|signed 'x'` |\n" +
		"\nWhat went wrong with B:\n\n- `connection refused`\n- `no answer`\n"
	if got := Compare(one, other, nil); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
