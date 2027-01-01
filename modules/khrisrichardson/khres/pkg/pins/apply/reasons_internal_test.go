// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// pinAt is the pin of purl on a line of a file, by a name of its own.
func pinAt(file string, line int, purl string) marker.Pin {
	return marker.Pin{File: file, Symbol: "A", Line: line, Purl: purl, Version: familyAt}
}

// A run that could not judge one pin names every pin it refused, however many they are.
func TestResult_Err_Refused(t *testing.T) {
	r := Result{
		Unjudged: []string{"one"},
		Refused: []Refusal{
			{File: groupFile, Rule: RuleMissing, Message: "two"},
			{File: lonerFile, Rule: RuleMoved, Message: "three"},
		},
	}

	want := "one\nrefused, by " + RuleMissing + ": " + groupFile + ": two\nrefused, by " +
		RuleMoved + ": " + lonerFile + ": three"
	if err := r.Err(); err == nil || err.Error() != want {
		t.Errorf("Err = %v; want %q", err, want)
	}
}

// What waits is named by its version, and by what the version names only when the pin is at
// that version.
func TestResult_Leave(t *testing.T) {
	const digest = "sha256:" + imageNew

	r := Result{}
	r.leave(&entry{version: latest}, []update{
		{NewValue: latest, NewDigest: digest}, {NewValue: newer, NewDigest: digest}, {NewValue: latest},
	}, []marker.Pin{pinAt(groupFile, 1, image)}, RulePolicy, whyOutside)

	got := make([]string, len(r.Held))
	for i := range r.Held {
		got[i] = r.Held[i].Message
	}

	if want := []string{
		"A: " + latest + " at " + digest + " waits: " + whyOutside,
		"A: " + newer + " waits: " + whyOutside, "A: " + latest + " waits: " + whyOutside,
	}; !slices.Equal(got, want) {
		t.Errorf("Held = %q; want %q", got, want)
	}
}

// A pin of a group is told the first reason that is its own, and that of no pin on the same
// line of another file or on another line of its file.
func TestGrouped_Keep(t *testing.T) {
	kept := func(file string, line int, why string) Refusal {
		return Refusal{File: file, Rule: RulePolicy, Message: "A: " + why, Line: line}
	}

	g := &grouped{
		entries: []entry{{}}, about: [][]marker.Pin{{pinAt(groupFile, 2, oneMember)}},
		why: make([]string, 1), stopped: make([]bool, 1), left: make([][]heldBack, 1),
		ask: &Lookups{},
	}

	g.keep(0, &Result{Held: []Refusal{
		kept(lonerFile, 2, "another file"), kept(groupFile, 1, "another line"),
		kept(groupFile, 2, "why it stays"), kept(groupFile, 2, "a later one"),
	}})

	if g.why[0] != "why it stays" || g.stopped[0] {
		t.Errorf("why = %q, stopped = %t; want its own reason, and not stopped", g.why[0], g.stopped[0])
	}
}

// A version that a group takes from a pin waits when it is newer than what the pin moves to,
// and not when it is that version or an older one.
func TestGrouped_Wait(t *testing.T) {
	source := tree.Files{groupFile: "A: " + familyAt + " # pin: " + oneMember + "\n"}
	g := &grouped{
		entries: []entry{{offered: &update{NewValue: familyNext}}},
		about:   [][]marker.Pin{{pinAt(groupFile, 1, oneMember)}}, moves: []bool{true},
		left: [][]heldBack{{
			{version: familyAt, why: "an old one"},
			{version: familyNext, why: "the same"},
			{version: familyLast, why: "a new one"},
		}},
		ask: &Lookups{},
	}

	r := Result{}
	if err := g.wait(t.Context(), source, &r); err != nil {
		t.Fatal(err)
	}

	if len(r.Held) != 1 || !strings.HasSuffix(r.Held[0].Message, familyLast+" waits: a new one") {
		t.Errorf("Held = %+v; want %s alone", r.Held, familyLast)
	}
}

// The newest version among tags says what a commit is, and the first of them when several
// say one version. A tag of no version says nothing.
func TestNewestOf(t *testing.T) {
	for _, c := range []struct {
		tags          []string
		name, version string
	}{
		{nil, "", ""},
		{[]string{"edge"}, "", ""},
		{[]string{"edge", newer, first, "stable"}, "", newer},
		{[]string{first, newer}, "", newer},
		{[]string{"a-v1.0.0", "b-v1.0.0"}, "a-", first},
	} {
		if name, version := newestOf(c.tags); name != c.name || version != c.version {
			t.Errorf("newestOf(%q) = %q, %q; want %q, %q", c.tags, name, version, c.name, c.version)
		}
	}
}
