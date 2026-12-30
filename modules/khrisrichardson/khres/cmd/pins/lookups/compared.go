// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package lookups

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// Followed is a lookup of a workspace's marked pins, and what following it does.
type Followed struct {
	// Name is what a reader calls the lookup.
	Name string
	// Found is what it found, and Applied what applying that did.
	Found   *LookedUp
	Applied *pinsapply.Result
	// After are the workspace's marked pins once it is applied.
	After []marker.Pin
}

// difference is a package that two lookups differ on.
type difference struct {
	// purl and from are the package and the version its pins are at.
	purl, from string
	// one and other are what following each lookup does with them, as table cells.
	one, other string
}

// Compare returns, in Markdown, each marked pin that the lookups one and other differ on,
// with what following each does and why: a pin that the two would leave at different
// versions, that only one knows a newer version of, or that one could not look up. Pins
// of one package that differ in the same way are one row, which counts them. What went
// wrong in either follows the table, and then passed, the rules of the update policy whose
// day has passed.
//
// It compares what is written and not what is offered, since apply judges the age of an
// image and who signed it, and holds back what a lookup that judges neither offers.
func Compare(one, other *Followed, passed []string) string {
	rows, counts, all := differences(one, other)

	agreed := all
	for _, n := range counts {
		agreed -= n
	}

	var b strings.Builder

	fmt.Fprintf(&b, "%s and %s agree on %d of %d pins.\n", one.Name, other.Name, agreed, all)

	if len(rows) > 0 {
		fmt.Fprintf(&b, "\n| Package | At | Pins | %s | %s |\n| :--- | :--- | ---: | :--- | :--- |\n",
			one.Name, other.Name)
	}

	for _, d := range rows {
		fmt.Fprintf(&b, "| `%s` | %s | %d | %s | %s |\n", d.purl, releaseCell(d.from), counts[d],
			d.one, d.other)
	}

	for _, f := range []*Followed{one, other} {
		wrong := slices.Concat(f.Found.Problems, f.Applied.Unjudged)
		if len(wrong) == 0 {
			continue
		}

		fmt.Fprintf(&b, "\nWhat went wrong with %s:\n\n", f.Name)

		for _, w := range wrong {
			fmt.Fprintf(&b, "- %s\n", quoted(w))
		}
	}

	if len(passed) > 0 {
		b.WriteString("\nRules of the update policy whose day has passed, to remove:\n\n")
	}

	for _, rule := range passed {
		fmt.Fprintf(&b, "- %s\n", quoted(rule))
	}

	return b.String()
}

// spot is where a pin is, which no two pins share.
type spot struct {
	file, symbol string
	line         int
}

// spotOf returns where p is.
func spotOf(p *marker.Pin) spot { return spot{file: p.File, symbol: p.Symbol, line: p.Line} }

// stand is what following a lookup does with one pin.
type stand struct {
	found *pinsreport.Found
	// to is the pin's value afterwards.
	to string
	// why says what apply held back or refused, and why.
	why []string
}

// stands returns what following f does with each pin, by where the pin is.
func (f *Followed) stands() map[spot]*stand {
	at := make(map[spot]*stand, len(f.Found.Found))

	for i := range f.Found.Found {
		found := &f.Found.Found[i]
		s := &stand{found: found, to: found.Pin.Value()}

		for _, r := range slices.Concat(f.Applied.Held, f.Applied.Refused) {
			if r.File == found.Pin.File && r.Line == found.Pin.Line {
				s.why = append(s.why, r.Message)
			}
		}

		at[spotOf(&found.Pin)] = s
	}

	for i := range f.After {
		if s, ok := at[spotOf(&f.After[i])]; ok {
			s.to = f.After[i].Value()
		}
	}

	return at
}

// differences returns what one and other differ on, in the order of their purls, how many
// pins each difference is about, and how many pins there are in all.
func differences(
	one, other *Followed,
) (rows []difference, counts map[difference]int, all int) {
	ones, others := one.stands(), other.stands()
	counts = map[difference]int{}
	spots := map[spot]bool{}

	for at := range ones {
		spots[at] = true
	}

	for at := range others {
		spots[at] = true
	}

	for at := range spots {
		a, b := ones[at], others[at]
		if a.agrees(b) {
			continue
		}

		pin := cmp.Or(a, b).found.Pin
		counts[difference{purl: pin.Purl, from: pin.Version, one: a.cell(), other: b.cell()}]++
	}

	rows = make([]difference, 0, len(counts))
	for d := range counts {
		rows = append(rows, d)
	}

	slices.SortFunc(rows, func(a, b difference) int {
		return cmp.Or(cmp.Compare(a.purl, b.purl), cmp.Compare(a.from, b.from),
			cmp.Compare(a.one, b.one), cmp.Compare(a.other, b.other))
	})

	return rows, counts, len(spots)
}

// agrees reports whether s and o leave one pin at the same version, for lookups that both
// read its source and both know of a newer version, or both of none.
func (s *stand) agrees(o *stand) bool {
	if s == nil || o == nil || s.to != o.to {
		return false
	}

	a, b := s.found.State, o.found.State
	if a == pinsreport.Unreadable || b == pinsreport.Unreadable {
		return false
	}

	return a == b || knowsNewer(a) && knowsNewer(b) || leftAlone(a) && leftAlone(b)
}

// leftAlone reports whether a lookup that found state asked nothing about the pin. A report
// says so of one written from a file and of one that something else moves in the same way.
func leftAlone(state pinsreport.State) bool {
	return state == pinsreport.Follows || state == pinsreport.Skipped
}

// knowsNewer reports whether a lookup that found state knows a newer version of the pin.
func knowsNewer(state pinsreport.State) bool {
	return state == pinsreport.Moves || state == pinsreport.Held
}

// cell returns, as a table cell, what following the lookup does with the pin, and why.
func (s *stand) cell() string {
	if s == nil {
		return "does not have it"
	}

	says := "stays"

	switch {
	case s.to != s.found.Pin.Value():
		says = "moves to `" + s.to + "`"
	case s.found.State == pinsreport.Unreadable:
		says = "could not be looked up"
	case knowsNewer(s.found.State):
		says = "stays, with `" + s.found.To.Version + "` newer"
	}

	var why []string

	for _, reason := range slices.Concat([]string{s.found.Why}, s.why) {
		if reason != "" {
			why = append(why, quoted(reason))
		}
	}

	if len(why) == 0 {
		return says
	}

	return says + ": " + strings.Join(why, "; ")
}

// quoted returns text from outside the workspace, as a registry's answer, in a code span
// on one line, so nothing in it is a link, a mention or the end of a table cell.
func quoted(text string) string {
	line := strings.Join(strings.Fields(text), " ")

	return "`" + strings.NewReplacer("`", "'", "|", `\|`).Replace(line) + "`"
}

// releaseCell returns a release as a table cell: in a code span, or a dash for none.
func releaseCell(release string) string {
	if release == "" {
		return "–"
	}

	return "`" + release + "`"
}
