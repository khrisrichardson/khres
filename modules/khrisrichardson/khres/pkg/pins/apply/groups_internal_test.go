// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

const (
	// oneMember and otherMember are the packages of family, a group, and loner is of none.
	oneMember, otherMember, loner = "pkg:npm/one", "pkg:npm/other", "pkg:npm/loner"
	family                        = "family"

	familyAt, familyNext, familyLast = "1.0.0", "1.1.0", "1.2.0"
	// apartAt and apartNext are versions of a member that is not at familyAt.
	apartAt, apartNext = "0.5.0", "0.6.0"

	whyGone, whyApprove = "it is gone", "someone approves"
	whySkipped          = "a script moves it"

	groupFile, lonerFile = "group/env.yaml", "loner/env.yaml"
)

// member is a pin of family at a version, and what the report offers it and holds back.
type member struct {
	at     string
	offers []string
	waits  string
	fails  bool
}

// member's entry in a report, as one of purl.
func (m *member) entry(t *testing.T, purl string) string {
	t.Helper()

	if m.waits != "" {
		return held(t, dep(t, purl, m.at, "", offer{m.waits, ""}))
	}

	offers := make([]offer, len(m.offers))
	for i, version := range m.offers {
		offers[i] = offer{version, ""}
	}

	entry := dep(t, purl, m.at, "", offers...)
	if m.fails {
		return edited(t, entry, `"warnings":[]`, `"warnings":[{"message":"no answer"}]`)
	}

	return entry
}

// groupCase is a report about family, and what comes of it.
type groupCase struct {
	one, other member
	stated     map[string]bool
	// outside is a version the policy leaves out for other alone, and missing one that
	// its source lacks.
	outside, missing string
	// approve is true when other's moves wait for someone's approval.
	approve bool
	// skip is true when something else moves other.
	skip bool
	// to are the versions they end at, and says what is said of what stays.
	to   [2]string
	says string
	rule string
}

// lookups returns the lookups of tt's workspace.
func (tt *groupCase) lookups() *Lookups {
	return &Lookups{
		Group: func(of []marker.Pin) string {
			if of[0].Purl == loner {
				return ""
			}

			return family
		},
		OneVersion: tt.stated,
		Approval: func(of []marker.Pin) string {
			if tt.approve && of[0].Purl == otherMember {
				return whyApprove
			}

			return ""
		},
		Skipped: func(pin *marker.Pin) string {
			if tt.skip && pin.Purl == otherMember {
				return whySkipped
			}

			return ""
		},
		Outside: func(of []marker.Pin) func(string) string {
			return func(version string) string {
				if of[0].Purl == otherMember && version == tt.outside {
					return whyOutside
				}

				return ""
			}
		},
		Versions: map[string]ReadVersion{npm: func(
			_ context.Context, name, version string,
		) (Standing, error) {
			if name == "other" && version == tt.missing {
				return Standing{Missing: whyGone}, nil
			}

			return Standing{}, nil
		}},
	}
}

// saysOf fails t unless got says of the pins that stay what tt wants, and not that the
// group stays for the group.
func (tt *groupCase) saysOf(t *testing.T, got *Result) {
	t.Helper()

	all := slices.Concat(got.Held, got.Refused)
	rule := cmp.Or(tt.rule, RuleGroup)

	if said := slices.ContainsFunc(all, func(r Refusal) bool {
		return r.Rule == rule && strings.Contains(r.Message, tt.says)
	}); said != (tt.says != "") {
		t.Errorf("Result = %+v; want %s to say %q", all, rule, tt.says)
	}

	if slices.ContainsFunc(all, func(r Refusal) bool {
		return strings.Count(r.Message, "moves together") > 1 ||
			(r.Rule == RuleApart) != (tt.rule == RuleApart) && r.Rule == RuleApart
	}) {
		t.Errorf("Result = %+v; want each held for its own reason, and none by %s", all, RuleApart)
	}
}

// The pins of a group move together or stay together, and what keeps one of them says so
// of the others. A pin of no group moves in every case.
func TestRunGroups(t *testing.T) {
	stayed := otherMember + " at " + familyAt + " stays: " + whySkipped
	one, needNot := map[string]bool{family: true}, map[string]bool{family: false}
	next := []string{familyNext}

	for name, tt := range map[string]groupCase{
		"both move": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt, offers: next},
			to: [2]string{familyNext, familyNext},
		},
		"the newest that both are offered": {
			one:   member{at: familyAt, offers: []string{familyNext, familyLast}},
			other: member{at: familyAt, offers: next},
			to:    [2]string{familyNext, familyNext}, says: otherMember + " at " + familyAt + " stays",
		},
		"the newest that both are offered, past one that only one is": {
			one:   member{at: familyAt, offers: []string{familyNext, familyLast}},
			other: member{at: familyAt, offers: []string{familyLast}},
			to:    [2]string{familyLast, familyLast},
		},
		"one is too young": {
			one:   member{at: familyAt, offers: next},
			other: member{at: familyAt, waits: familyNext},
			to:    [2]string{familyAt, familyAt}, says: tooRecent,
		},
		"a rule holds one": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt, offers: next},
			outside: familyNext,
			to:      [2]string{familyAt, familyAt}, says: whyOutside,
		},
		"a rule holds one, which is offered more than the other": {
			one:     member{at: familyAt, offers: next},
			other:   member{at: familyAt, offers: []string{familyNext, familyLast}},
			outside: familyNext,
			to:      [2]string{familyAt, familyAt}, says: whyOutside,
		},
		"one has no such version": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt},
			to: [2]string{familyAt, familyAt}, says: "does not offer it that version",
		},
		"its source lacks what one is offered": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt, offers: next},
			missing: familyNext,
			to:      [2]string{familyAt, familyAt}, says: whyGone,
		},
		"the source of one lacks the newest that both are offered": {
			one:     member{at: familyAt, offers: next},
			other:   member{at: familyAt, offers: []string{familyNext, familyLast}},
			missing: familyNext,
			to:      [2]string{familyAt, familyAt},
			says:    whyGone,
		},
		"one could not be looked up": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt, fails: true},
			to: [2]string{familyAt, familyAt}, says: "no answer",
		},
		"something else moves one": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt}, skip: true,
			to: [2]string{familyAt, familyAt}, says: stayed,
		},
		"something else moves one, which the report offers it too": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt, offers: next},
			skip: true,
			to:   [2]string{familyAt, familyAt}, says: stayed,
		},
		"at different versions, something else moves one that is offered another": {
			one:   member{at: familyAt, offers: next},
			other: member{at: apartAt, offers: []string{apartNext}},
			skip:  true,
			to:    [2]string{familyNext, apartAt}, says: whySkipped, rule: RulePolicy,
		},
		"at different versions, something else moves one that could not be looked up": {
			one: member{at: familyAt, offers: next}, other: member{at: apartAt, fails: true},
			skip: true,
			to:   [2]string{familyNext, apartAt},
		},
		"at different versions, both move": {
			one:   member{at: familyAt, offers: next},
			other: member{at: apartAt, offers: []string{apartNext}},
			to:    [2]string{familyNext, apartNext},
		},
		"at different versions, one is current": {
			one: member{at: familyAt, offers: next}, other: member{at: apartAt},
			to: [2]string{familyNext, apartAt},
		},
		"at different versions, one is too young": {
			one: member{at: familyAt, offers: next}, other: member{at: apartAt, waits: apartNext},
			to: [2]string{familyAt, apartAt}, says: tooRecent,
		},
		"at different versions, the policy leaves out what one waits for": {
			one: member{at: familyAt, offers: next}, other: member{at: apartAt, waits: apartNext},
			outside: apartNext,
			to:      [2]string{familyNext, apartAt},
		},
		"at different versions, one waits for approval": {
			one:     member{at: familyAt, offers: next},
			other:   member{at: apartAt, offers: []string{apartNext}},
			approve: true,
			to:      [2]string{familyAt, apartAt}, says: whyApprove,
		},
		"at different versions, the source of one lacks what it is offered": {
			one:     member{at: familyAt, offers: next},
			other:   member{at: apartAt, offers: []string{apartNext}},
			missing: apartNext,
			to:      [2]string{familyAt, apartAt}, says: whyGone,
		},
		"at different versions, one could not be looked up": {
			one: member{at: familyAt, offers: next}, other: member{at: apartAt, fails: true},
			to: [2]string{familyAt, apartAt}, says: "no answer",
		},
		"at different versions, the policy leaves out what one is offered": {
			one:     member{at: familyAt, offers: next},
			other:   member{at: apartAt, offers: []string{apartNext}},
			outside: apartNext,
			to:      [2]string{familyNext, apartAt},
		},
		"at one version, which they need not be": {
			one: member{at: familyAt, offers: next}, other: member{at: familyAt},
			stated: needNot,
			to:     [2]string{familyNext, familyAt},
		},
		"apart, though they are to be at one version": {
			one: member{at: familyNext}, other: member{at: familyAt},
			stated: one,
			to:     [2]string{familyNext, familyAt}, says: "move them to one by hand", rule: RuleApart,
		},
		"apart, and the one behind catches up": {
			one:    member{at: familyNext},
			other:  member{at: familyAt, offers: []string{familyNext, familyLast}},
			stated: one,
			to:     [2]string{familyNext, familyNext}, says: oneMember + " at " + familyNext + " stays",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Run(t.Context(), groupTree(tt.one.at, tt.other.at, familyAt), reportOf(
				tt.one.entry(t, oneMember), tt.other.entry(t, otherMember),
				dep(t, loner, familyAt, "", offer{familyNext, ""})), tt.lookups())
			if err != nil {
				t.Fatal(err)
			}

			want := groupTree(tt.to[0], tt.to[1], familyNext)
			if tt.to == [2]string{tt.one.at, tt.other.at} {
				delete(want, groupFile)
			}

			if !maps.Equal(got.Written, map[string]string(want)) {
				t.Errorf("Written = %v, want %v", got.Written, want)
			}

			tt.saysOf(t, got)
		})
	}
}

// groupTree returns a workspace with the two pins of family and loner's, at versions.
func groupTree(one, other, alone string) tree.Files {
	pin := func(name, version, purl string) string {
		return name + ": " + version + " # pin: " + purl + "\n"
	}

	return tree.Files{
		groupFile: pin("ONE", one, oneMember) + pin("OTHER", other, otherMember),
		lonerFile: pin("LONER", alone, loner),
	}
}

// A pin of a group that the report says nothing of keeps the rest where they are.
func TestRunGroupUnlisted(t *testing.T) {
	ask := &Lookups{
		Group: func([]marker.Pin) string { return family },
		Versions: map[string]ReadVersion{
			npm: func(context.Context, string, string) (Standing, error) { return Standing{}, nil },
		},
	}

	got, err := Run(t.Context(), groupTree(familyAt, familyAt, familyAt), reportOf(
		dep(t, oneMember, familyAt, "", offer{familyNext, ""}),
		dep(t, loner, familyAt, "", offer{familyNext, ""})), ask)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Written) > 0 || len(got.Held) == 0 ||
		!strings.Contains(got.Held[0].Message, "no entry for "+otherMember) {
		t.Errorf("Written = %v, Held = %+v; want nothing to move without %s", got.Written, got.Held,
			otherMember)
	}
}

// Each pin that a group keeps back is told of the one that can't move, and not of another
// that waits for the same one, though the report lists that first.
func TestRunGroupNamesWhatStays(t *testing.T) {
	ask := &Lookups{
		Group: func([]marker.Pin) string { return family },
		Versions: map[string]ReadVersion{
			npm: func(context.Context, string, string) (Standing, error) { return Standing{}, nil },
		},
	}

	for name, last := range map[string]member{
		"too young":          {at: familyAt, waits: familyNext},
		"not looked up":      {at: familyAt, fails: true},
		"no such version":    {at: familyAt},
		"another at the end": {at: familyAt, offers: []string{familyLast}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Run(t.Context(), groupTree(familyAt, familyAt, familyAt), reportOf(
				dep(t, oneMember, familyAt, "", offer{familyNext, ""}),
				dep(t, otherMember, familyAt, "", offer{familyNext, ""}),
				last.entry(t, loner)), ask)
			if err != nil {
				t.Fatal(err)
			}

			told := map[string]bool{}

			for _, kept := range got.Held {
				if kept.Rule == RuleGroup && kept.File == groupFile {
					told[kept.Message] = strings.Contains(kept.Message, loner+" at "+familyAt+" stays")
				}
			}

			if len(told) != 2 || slices.Contains(slices.Collect(maps.Values(told)), false) {
				t.Errorf("Held = %+v; want both others to wait for %s", got.Held, loner)
			}
		})
	}
}

// A pin that takes what its version names now, and no other version, waits for no group.
func TestNarrowKeepsVersion(t *testing.T) {
	again := update{NewValue: familyNext, NewDigest: imageNew}
	g := &grouped{
		entries: []entry{
			{purl: oneMember, version: familyNext, offers: []update{again}},
			{purl: otherMember, version: familyAt},
		},
		about: make([][]marker.Pin, 2), left: make([][]heldBack, 2),
		groups: []string{family}, of: []string{family, family},
		ask: &Lookups{OneVersion: map[string]bool{family: true}},
	}

	g.narrow()

	if got := g.entries[0].offers; !slices.Equal(
		[]string{again.NewValue, again.NewDigest}, []string{got[0].NewValue, got[0].NewDigest}) {
		t.Errorf("offers = %+v, want %+v", got, again)
	}
}

// A version is one however its source writes it.
func TestBare(t *testing.T) {
	for version, want := range map[string]string{
		"v" + familyLast: familyLast, familyLast: familyLast,
		"kustomize/v5.0.0": "5.0.0", "latest": "latest",
		"version": "version", "": "",
	} {
		if got := bare(version); got != want {
			t.Errorf("bare(%q) = %q, want %q", version, got, want)
		}
	}
}
