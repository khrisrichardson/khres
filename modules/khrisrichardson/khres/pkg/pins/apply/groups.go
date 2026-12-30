// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// grouped is what becomes of the entries of a report, some of whose pins move together.
type grouped struct {
	entries []entry
	// about are the pins each entry is about.
	about [][]marker.Pin
	// groups are the names of the groups, sorted, and of the group each entry is of, or
	// empty for one of none.
	groups []string
	of     []string
	// unlisted names a pin of a group that no entry is about, by the group.
	unlisted map[string]string
	// moves says of each entry that its pins move, and why, of one whose pins do not, what
	// keeps them.
	moves []bool
	why   []string
	// stopped says of each entry that its pins have a newer version they can't move to,
	// one that the update policy allows them.
	stopped []bool
	// left are the versions that narrow took from each entry, and why.
	left [][]heldBack
	ask  *Lookups
}

// groupsOf returns the groups that ask has the pins of entries in, of all, a source's.
func groupsOf(all []marker.Pin, entries []entry, about [][]marker.Pin, ask *Lookups) *grouped {
	g := &grouped{
		entries: entries, about: about, of: make([]string, len(entries)),
		unlisted: map[string]string{}, moves: make([]bool, len(entries)),
		why: make([]string, len(entries)), stopped: make([]bool, len(entries)),
		left: make([][]heldBack, len(entries)), ask: ask,
	}

	if ask.Group == nil {
		return g
	}

	for i := range entries {
		g.of[i] = ask.Group(about[i])
	}

	for i := range all {
		covered := slices.ContainsFunc(entries, func(e entry) bool { return e.covers(&all[i]) })
		if name := ask.Group(all[i : i+1]); name != "" && !covered {
			g.unlisted[name] = all[i].Purl + " at " + all[i].Version
		}
	}

	g.groups = slices.DeleteFunc(slices.Clone(g.of), func(name string) bool { return name == "" })
	slices.Sort(g.groups)
	g.groups = slices.Compact(g.groups)

	return g
}

// members returns the places of the entries of the group name.
func (g *grouped) members(name string) []int {
	var members []int

	for i := range g.of {
		if g.of[i] == name {
			members = append(members, i)
		}
	}

	return members
}

// one reports whether the pins of members, the group name's, are to be at one version: as
// the workspace states, or else when they are at one now.
func (g *grouped) one(name string, members []int) bool {
	if stated, ok := g.ask.OneVersion[name]; ok {
		return stated
	}

	first := bare(g.entries[members[0]].version)

	return !slices.ContainsFunc(members, func(i int) bool {
		return bare(g.entries[i].version) != first
	})
}

// narrow leaves each entry of a group that is to be at one version only the versions that
// all of the group can end at.
func (g *grouped) narrow() {
	for _, name := range g.groups {
		members := g.members(name)
		if !g.one(name, members) {
			continue
		}

		// What each member loses follows from what the report offers all of them, so none
		// loses it before the last is judged.
		kept := make([][]update, len(members))

		for k, i := range members {
			e := &g.entries[i]
			for _, o := range e.offers {
				why := g.lacking(name, members, bare(o.NewValue))
				if o.NewValue == e.version || why == "" {
					kept[k] = append(kept[k], o)

					continue
				}

				g.left[i] = append(g.left[i], heldBack{version: o.NewValue, why: why})
			}
		}

		for k, i := range members {
			g.entries[i].offers = kept[k]
		}
	}
}

// lacking returns why members, the group name's, can't all end at version, or nothing when
// they can.
func (g *grouped) lacking(name string, members []int, version string) string {
	for _, i := range members {
		if e := &g.entries[i]; !reaches(e, version) {
			why := "the report does not offer it that version"
			if known := cmp.Or(e.skipped, e.failed); known != "" {
				why = known
			}

			for _, h := range e.held {
				if bare(h.version) == version {
					why = h.why
				}
			}

			return stays(name, e, why)
		}
	}

	return ""
}

// hold has r hold each entry whose pins would move to another version without the rest of
// their group.
func (g *grouped) hold(r *Result) {
	for _, name := range g.groups {
		members := g.members(name)

		why := g.staying(name, members)
		if why == "" {
			continue
		}

		for _, i := range members {
			if e := &g.entries[i]; g.changes(i) {
				g.moves[i] = false
				r.Held = append(r.Held,
					refusals(g.about[i], RuleGroup, e.offered.NewValue+" waits: "+why)...)
			}
		}
	}
}

// staying returns why the pins of members, the group name's, may not move as they would, or
// nothing when they may. Those that are to be at one version must end at one. Of any other
// group, no member may stay that has a newer version it can't move to. One that has none, or
// that something else moves, keeps nothing back.
func (g *grouped) staying(name string, members []int) string {
	if pin := g.unlisted[name]; pin != "" {
		return fmt.Sprintf("group %s moves together, and the report has no entry for %s", name, pin)
	}

	one := g.one(name, members)
	if one && g.end(members) != "" {
		return ""
	}

	for _, i := range members {
		if !g.changes(i) && (one || g.stopped[i]) {
			return stays(name, &g.entries[i], g.why[i])
		}
	}

	if !one {
		return ""
	}

	apart := make([]string, len(members))
	for k, i := range members {
		apart[k] = g.entries[i].purl + " at " + g.entries[i].offered.NewValue
	}

	return fmt.Sprintf("group %s is to be at one version, and would end with %s", name,
		strings.Join(apart, " and "))
}

// end returns the one version that the pins of members end at, or nothing when they end at
// several.
func (g *grouped) end(members []int) string {
	end := ""

	for _, i := range members {
		version := bare(g.entries[i].version)
		if g.changes(i) {
			version = bare(g.entries[i].offered.NewValue)
		}

		if end != "" && end != version {
			return ""
		}

		end = version
	}

	return end
}

// apart has r refuse the pins of each group that the workspace states to be at one version
// and that ends at several.
func (g *grouped) apart(r *Result) {
	for _, name := range g.groups {
		members := g.members(name)
		if !g.ask.OneVersion[name] || g.end(members) != "" {
			continue
		}

		at := make([]string, len(members))
		for k, i := range members {
			at[k] = g.entries[i].purl + " at " + g.entries[i].version
		}

		for _, i := range members {
			r.refuse(g.about[i], RuleApart, fmt.Sprintf("group %s is to be at one version, and has %s: "+
				"move them to one by hand", name, strings.Join(at, " and ")))
		}
	}
}

// keep records why the pins of the entry at i stay, which r may say, and whether that is
// for a version the update policy allows them.
func (g *grouped) keep(i int, r *Result) {
	if why := g.entries[i].skipped; why != "" {
		g.why[i] = why

		return
	}

	why, stopped := g.stopping(i, r)
	if stopped {
		g.why[i], g.stopped[i] = why, true

		return
	}

	// What the policy leaves out says it, or else what the group does.
	for _, kept := range r.Held {
		if g.isOf(i, &kept) && g.why[i] == "" {
			g.why[i] = said(&g.about[i][0], &kept)
		}
	}

	for _, h := range g.left[i] {
		g.why[i] = cmp.Or(g.why[i], h.version+" waits: "+h.why)
	}
}

// wait has r hold the versions that narrow took from the entries, but for one that is no
// newer than what its pins move to.
func (g *grouped) wait(ctx context.Context, source tree.Tree, r *Result) error {
	for i := range g.left {
		if len(g.left[i]) == 0 {
			continue
		}

		compare, err := orderOf(ctx, source, g.about[i])
		if err != nil {
			return err
		}

		for _, h := range g.left[i] {
			if g.moves[i] {
				order, err := compare(h.version, g.entries[i].offered.NewValue)
				if err == nil && order <= 0 {
					continue
				}
			}

			r.Held = append(r.Held,
				refusals(g.about[i], RuleGroup, h.version+" waits: "+h.why)...)
		}
	}

	return nil
}

// stopping returns what keeps the pins of the entry at i from a version that the update
// policy allows them, as r says it, and false when nothing does.
func (g *grouped) stopping(i int, r *Result) (why string, stopped bool) {
	e := &g.entries[i]

	for _, message := range r.Unjudged {
		if after, ok := strings.CutPrefix(message, e.String()+": "); ok {
			return after, true
		}
	}

	for _, kept := range slices.Concat(r.Refused, r.Held) {
		if !g.isOf(i, &kept) {
			continue
		}

		switch kept.Rule {
		case RulePolicy, RuleReport:
			// The report holds back what the policy leaves out, too, so what it holds is asked
			// below.
		default:
			return said(&g.about[i][0], &kept), true
		}
	}

	for _, h := range e.held {
		if g.allows(i, h.version) {
			return h.version + " waits: " + h.why, true
		}
	}

	return "", false
}

// isOf reports whether kept is about the first pin of the entry at i.
func (g *grouped) isOf(i int, kept *Refusal) bool {
	of := &g.about[i][0]

	return kept.File == of.File && kept.Line == of.Line
}

// said returns what kept says of p, without the name p has in its file.
func said(p *marker.Pin, kept *Refusal) string {
	return strings.TrimPrefix(kept.Message, p.Symbol+": ")
}

// allows reports whether the update policy lets the pins of the entry at i move to version,
// or something else says which they may move to.
func (g *grouped) allows(i int, version string) bool {
	if g.ask.Outside == nil {
		return true
	}

	outside := g.ask.Outside(g.about[i])

	return outside == nil || outside(version) == ""
}

// changes reports whether the pins of the entry at i move to another version, and not only
// to what their version names now.
func (g *grouped) changes(i int) bool {
	return g.moves[i] && g.entries[i].offered.NewValue != g.entries[i].version
}

// stays returns that the group name waits for e, whose pins stay for the reason why.
func stays(name string, e *entry, why string) string {
	if why == "" {
		why = "the report offers it no other version"
	}

	return fmt.Sprintf("group %s moves together, and %s stays: %s", name, &e.key, why)
}

// reaches reports whether e is at version, as bare returns it, or offers it.
func reaches(e *entry, version string) bool {
	return bare(e.version) == version || slices.ContainsFunc(e.offers, func(o update) bool {
		return bare(o.NewValue) == version
	})
}

// prefixed matches a version that starts with a v, after the path that a Git tag of a part
// of a repository has, as kustomize/v5.0.0.
var prefixed = regexp.MustCompile(`^(?:.*/)?v(\d.*)$`)

// bare returns version without what one source writes before the number and another does
// not, so that v1.2.0 of an image is 1.2.0 of its chart.
func bare(version string) string {
	if of := prefixed.FindStringSubmatch(version); of != nil {
		return of[1]
	}

	return version
}
