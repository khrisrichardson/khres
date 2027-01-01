// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package osv

import (
	"fmt"
	"slices"

	"golang.org/x/mod/semver"
)

// An Order compares two versions of a package as cmp.Compare does, and fails on one that it
// can't read, as on a range. Its methods do for an ecosystem whose versions order so, as
// PyPI's do by PEP 440, what the functions of their names do for semantic versions. Each
// fails, and says nothing of the version, when it can't read one that it needs.
type Order func(a, b string) (int, error)

// Affecting does what the function Affecting does.
func (o Order) Affecting(p Package, vulns []*Vulnerability) ([]string, error) {
	r := reading{order: o}
	ids := r.affecting(p, vulns)

	return ids, r.failed(p)
}

// Naming does what the function Naming does.
func (o Order) Naming(p Package, vulns []*Vulnerability) ([]string, error) {
	r := reading{order: o}
	ids := r.naming(p, vulns)

	return ids, r.failed(p)
}

// Refusal does what the function Refusal does.
func (o Order) Refusal(p Package, vulns []*Vulnerability) (string, error) {
	named, err := o.Naming(p, vulns)

	return refused(named), err
}

// FixWithin does what the function FixWithin does.
func (o Order) FixWithin(
	p Package, vulns []*Vulnerability, allowed func(version string) bool,
) (string, error) {
	r := reading{order: o}
	fix := r.fixWithin(p, vulns, allowed)

	return fix, r.failed(p)
}

// Trades does what the function Trades does.
func (o Order) Trades(p Package, vulns []*Vulnerability) ([]Trade, error) {
	r := reading{order: o}
	trades := r.trades(p, vulns)

	return trades, r.failed(p)
}

// Unranged returns those of a's Versions that none of its Ranges includes, as Affected's does.
// A version that o can't read is one of them: osv.dev lists every release there has been, and
// some are older than the way their ecosystem writes versions.
func (o Order) Unranged(a *Affected) ([]string, error) {
	r := reading{order: o}

	var out []string

	for _, version := range a.Versions {
		if r.reads(version) != nil || !r.ranges(a, version) {
			out = append(out, version)
		}
	}

	return out, r.failed(Package{Ecosystem: a.Package.Ecosystem, Name: a.Package.Name})
}

// A reading compares versions by order, or as semantic ones without it, and keeps the first
// that could not be read. What was made of it is then worth nothing.
type reading struct {
	order Order
	err   error
}

// failed returns why what was read of p is worth nothing, or nil.
func (r *reading) failed(p Package) error {
	if r.err == nil {
		return nil
	}

	return fmt.Errorf("the vulnerabilities of %s's %s: %w", p.Ecosystem, p.Name, r.err)
}

// reads returns why version can't be read, or nil. A semantic version always is: one that is
// none orders below every other.
func (r *reading) reads(version string) error {
	if r.order == nil {
		return nil
	}

	_, err := r.order(version, version)

	return err
}

// compare orders a and b as cmp.Compare does. The start of all versions, "0" in a record, is
// below every other.
func (r *reading) compare(a, b string) int {
	if r.order == nil {
		return semver.Compare(canonical(a), canonical(b))
	}

	switch {
	case a == start && b == start:
		return 0
	case a == start:
		return -1
	case b == start:
		return 1
	}

	n, err := r.order(a, b)
	if err != nil && r.err == nil {
		r.err = err
	}

	return n
}

// is reports whether listed, a version that a record names, is version, which r reads. One
// that r can't read is another.
func (r *reading) is(listed, version string) bool {
	if r.order == nil {
		return canonical(listed) == canonical(version)
	}

	if listed == version {
		return true
	}

	n, err := r.order(listed, version)

	return err == nil && n == 0
}

func (r *reading) affecting(p Package, vulns []*Vulnerability) []string {
	var ids []string

	for _, v := range vulns {
		if r.affects(v, p) {
			ids = append(ids, v.ID)
		}
	}

	return ids
}

func (r *reading) naming(p Package, vulns []*Vulnerability) []string {
	var ids []string

	for _, v := range vulns {
		if r.affects(v, p) && !slices.ContainsFunc(v.Affected, func(a Affected) bool {
			return a.names(p) && r.ranges(&a, p.Version)
		}) {
			ids = append(ids, v.ID)
		}
	}

	return ids
}

// affects reports whether v names p's version, or a range of v includes it.
func (r *reading) affects(v *Vulnerability, p Package) bool {
	if err := r.reads(p.Version); err != nil {
		r.err = err

		return false
	}

	return slices.ContainsFunc(v.Affected, func(a Affected) bool {
		return a.names(p) &&
			(r.ranges(&a, p.Version) || slices.ContainsFunc(a.Versions, func(version string) bool {
				return r.is(version, p.Version)
			}))
	})
}

// ranges reports whether one of a's Ranges includes version.
func (r *reading) ranges(a *Affected, version string) bool {
	return slices.ContainsFunc(a.Ranges, func(of Range) bool { return r.within(&of, version) })
}

// within reports whether of includes version: the last event at or below it, in
// version order, opened the range rather than closing it. A range osv.dev
// orders by git commit, not by version, affects no version here.
func (r *reading) within(of *Range, version string) bool {
	if !of.versions() {
		return false
	}

	in := false
	events := slices.Clone(of.Events)
	slices.SortStableFunc(events, func(a, b Event) int {
		return r.compare(a.version(), b.version())
	})

	for _, e := range events {
		switch {
		case e.Introduced != "":
			if e.Introduced == start || r.compare(version, e.Introduced) >= 0 {
				in = true
			}
		case e.Ends != "" || e.Fixed != "":
			if r.compare(version, e.version()) >= 0 {
				in = false
			}
		case e.LastAffected != "":
			if r.compare(version, e.LastAffected) > 0 {
				in = false
			}
		}
	}

	return in
}

func (r *reading) fixWithin(
	p Package, vulns []*Vulnerability, allowed func(version string) bool,
) string {
	best, left, named := p.Version, len(r.affecting(p, vulns)), false

	for _, fix := range r.fixesAbove(p, vulns) {
		if allowed != nil && !allowed(fix) {
			continue
		}

		names := len(r.naming(p.at(fix), vulns))

		n := len(r.affecting(p.at(fix), vulns)) - names
		if n < left || n == left && named && names == 0 {
			best, left, named = fix, n, names > 0
		}
	}

	return best
}

func (r *reading) trades(p Package, vulns []*Vulnerability) []Trade {
	var trades []Trade

	left := r.affecting(p, vulns)

	for _, fix := range r.fixesAbove(p, vulns) {
		has := r.affecting(p.at(fix), vulns)
		if len(has) == 0 || len(r.naming(p.at(fix), vulns)) > 0 {
			continue
		}

		t := Trade{Version: fix, Has: has}

		for _, id := range left {
			if !slices.Contains(has, id) {
				t.Fixes = append(t.Fixes, id)
			}
		}

		if len(t.Fixes) > 0 {
			trades = append(trades, t)
			left = slices.DeleteFunc(left, func(id string) bool { return slices.Contains(t.Fixes, id) })
		}
	}

	return trades
}

// fixesAbove returns the versions above p's own that a range of vulns fixes p at,
// smallest first.
func (r *reading) fixesAbove(p Package, vulns []*Vulnerability) []string {
	var fixes []string

	for _, v := range vulns {
		for _, fix := range v.fixes(p, Event.release) {
			if r.compare(fix, p.Version) > 0 {
				fixes = append(fixes, fix)
			}
		}
	}

	slices.SortFunc(fixes, r.compare)

	return fixes
}
