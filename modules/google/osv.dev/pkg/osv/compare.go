// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package osv

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// ErrUnknown is why osv.dev has no answer: it has no such record.
var ErrUnknown = errors.New("osv.dev has no such record")

// A Difference is what a copy of osv.dev's records says otherwise than osv.dev does.
type Difference struct {
	// ID is the vulnerability's, and Says what differs.
	ID, Says string
	// Since is what may have changed after the copy was made, so that it may have been right
	// then: the time of osv.dev's record, or a release of the package. It is "" when nothing
	// did, so the copy never was what osv.dev said.
	Since string
}

// unknownTime is Since of a record that doesn't say when it was modified.
const unknownTime = "an unknown time"

// A Copy is what somebody recorded of osv.dev's records.
type Copy struct {
	// Records are the records, each with only what it says of the packages of the copy, and
	// each fix as FixedBy may have written it.
	Records []*Vulnerability
	// Ecosystem is the packages', as osv.dev names it.
	Ecosystem string
	// Made is when they were read, at the latest.
	Made time.Time
	// Covers reports whether the copy has what is known of the package name.
	Covers func(name string) bool
	// Order is how the packages' versions order, or nil for semantic versions.
	Order Order
	// Release returns what the registry has of version of the package name.
	Release func(ctx context.Context, name, version string) (Release, error)
}

// Release is what a registry has of a version.
type Release struct {
	// Out is whether the registry has it, and Withdrawn whether its publisher says not to use
	// it.
	Out, Withdrawn bool
	// At is when it was released, or the zero time when the registry doesn't say.
	At time.Time
}

// anyRelease is Since of what a release of the package may have changed.
const anyRelease = "a release of the package"

// Differences returns what c says otherwise than known, the records that osv.dev has now, in
// the form of c's, sorted by ID. A record of c that known lacks is read again with client,
// since osv.dev may have withdrawn it, or another may have its place. A record of c must say
// all that osv.dev's says of the packages that c covers and nothing else, but for the release
// that each fix moves to, which is judged by the registry.
func (c *Copy) Differences(
	ctx context.Context, client *http.Client, known []*Vulnerability,
) ([]Difference, error) {
	if slices.Contains(c.Records, nil) {
		return nil, errors.New("the copy has a record that says nothing")
	}

	had, now := byID(c.Records), byID(known)
	found := twice(c.Records)

	for _, id := range slices.Sorted(maps.Keys(now)) {
		difference, err := c.listed(ctx, had[id], now[id])
		if err != nil {
			return nil, fmt.Errorf("the fixes of %s: %w", id, err)
		}

		if difference != nil {
			found = append(found, *difference)
		}
	}

	for _, id := range slices.Sorted(maps.Keys(had)) {
		if now[id] != nil {
			continue
		}

		difference, err := c.gone(ctx, client, had[id], now)
		if err != nil {
			return nil, fmt.Errorf("read %s again: %w", id, err)
		}

		if difference != nil {
			found = append(found, *difference)
		}
	}

	slices.SortStableFunc(found, func(a, b Difference) int { return strings.Compare(a.ID, b.ID) })

	return found, nil
}

// listed returns the difference between had, a record of c or nil for none, and v, the same one
// that osv.dev lists, or nil when they say the same of the packages that c covers.
func (c *Copy) listed(ctx context.Context, had, v *Vulnerability) (*Difference, error) {
	says := compare(c.covered(had), c.covered(v))

	switch {
	case had == nil && says == "":
		return nil, nil //nolint:nilnil // a record that says nothing here is no difference
	case had == nil:
		says = "is missing"
	case says == "":
		says = related(had, v)
	}

	if says != "" {
		return &Difference{ID: v.ID, Says: says, Since: c.since(v)}, nil
	}

	says, since, err := c.releases(ctx, had, v)
	if says == "" || err != nil {
		return nil, err
	}

	return &Difference{ID: v.ID, Says: says, Since: since}, nil
}

// gone returns the difference that had is, a record of c that osv.dev no longer names among
// now, or nil when it says nothing of the packages that c covers.
func (c *Copy) gone(
	ctx context.Context, client *http.Client, had *Vulnerability, now map[string]*Vulnerability,
) (*Difference, error) {
	covered := c.covered(had)
	if len(covered) == 0 {
		return nil, nil //nolint:nilnil // a record that says nothing here is no difference
	}

	record, err := vulnerability(ctx, client, had.ID)
	if errors.Is(err, ErrUnknown) {
		return &Difference{ID: had.ID, Says: "is no record of osv.dev"}, nil
	}

	if err != nil {
		return nil, err
	}

	if says := related(had, &Vulnerability{}); says != "" {
		return &Difference{ID: had.ID, Says: says}, nil
	}

	// The copy's record may lack the ranges that are not of versions.
	whole, err := c.unranged(c.covered(record))
	if err != nil {
		return nil, err
	}

	if says := compare(covered, whole); says != "" && compare(covered, versioned(whole)) != "" {
		return &Difference{ID: had.ID, Says: says, Since: c.since(record)}, nil
	}

	for _, m := range moves(covered, covered) {
		if says, err := c.wrong(ctx, m); says != "" || err != nil {
			return &Difference{ID: had.ID, Says: says}, err
		}
	}

	if record.Withdrawn != "" {
		return &Difference{
			ID: had.ID, Says: "is a record that osv.dev withdrew", Since: c.after(record.Withdrawn),
		}, nil
	}

	for _, alias := range record.Aliases {
		if other := now[alias]; other != nil {
			return &Difference{
				ID: had.ID, Says: "is a record whose place " + alias + " has", Since: c.since(other),
			}, nil
		}
	}

	return &Difference{
		ID: had.ID, Says: "is a record that osv.dev does not list for its package", Since: unknownTime,
	}, nil
}

// byID returns records by their IDs.
func byID(records []*Vulnerability) map[string]*Vulnerability {
	out := make(map[string]*Vulnerability, len(records))
	for _, v := range records {
		out[v.ID] = v
	}

	return out
}

// twice returns a difference for each ID that several of records have. A reader may go by any
// of them.
func twice(records []*Vulnerability) []Difference {
	// Each ID, and whether it was seen again.
	again := map[string]bool{}

	var out []Difference

	for _, v := range records {
		reported, seen := again[v.ID]
		again[v.ID] = seen

		if seen && !reported {
			out = append(out, Difference{ID: v.ID, Says: "is there more than once"})
		}
	}

	return out
}

// since returns when v was last modified, or "" when that was before c was made.
func (c *Copy) since(v *Vulnerability) string { return c.after(v.Modified) }

// after returns at, a time as osv.dev writes one, or "" when it is before c was made.
func (c *Copy) after(at string) string {
	changed, err := time.Parse(time.RFC3339, at)

	switch {
	case err != nil:
		return unknownTime
	case changed.Before(c.Made):
		return ""
	default:
		return at
	}
}

// covered returns what v, nil for none, says of the packages that c covers.
func (c *Copy) covered(v *Vulnerability) []Affected {
	if v == nil {
		return nil
	}

	var out []Affected

	for i := range v.Affected {
		if a := &v.Affected[i]; a.Package.Ecosystem == c.Ecosystem && c.Covers(a.Package.Name) {
			out = append(out, *a)
		}
	}

	return out
}

// unranged returns affected, each with only those of its versions outside its ranges, as the
// records of c have them.
func (c *Copy) unranged(affected []Affected) ([]Affected, error) {
	out := slices.Clone(affected)

	for i := range out {
		var err error
		if out[i].Versions, err = c.Order.Unranged(&out[i]); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// compare orders a and b, versions of the package name, by c's Order.
func (c *Copy) compare(name, a, b string) (int, error) {
	r := reading{order: c.Order}
	n := r.compare(a, b)

	return n, r.failed(Package{Ecosystem: c.Ecosystem, Name: name})
}

// versioned returns affected with only its ranges of versions, so without those of commits.
func versioned(affected []Affected) []Affected {
	out := slices.Clone(affected)
	for i := range out {
		out[i].Ranges = slices.DeleteFunc(slices.Clone(out[i].Ranges), func(r Range) bool {
			return !r.versions()
		})
	}

	return out
}

// compare returns what had, of a copy, says otherwise than want, of osv.dev, or "". Which
// release a fix moves to doesn't count.
func compare(had, want []Affected) string {
	if same(had, want) {
		return ""
	}

	got, wanted := said(had), said(want)

	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		if !slices.Equal(got[name], wanted[name]) {
			return fmt.Sprintf("says %s of %s, and osv.dev says %s",
				orNothing(got[name]), name, orNothing(wanted[name]))
		}
	}

	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, ok := wanted[name]; !ok {
			return "names " + name + ", which osv.dev's record does not"
		}
	}

	return "has its ranges in another order than osv.dev's record"
}

// related returns what had says otherwise than want of itself and of the other records that
// it is one with, or "". A reader leaves out a record by those.
func related(had, want *Vulnerability) string {
	if had.Withdrawn == want.Withdrawn && slices.Equal(had.Aliases, want.Aliases) &&
		slices.Equal(had.Upstream, want.Upstream) {
		return ""
	}

	return "is withdrawn, or has aliases, otherwise than osv.dev's record in the file's form"
}

// same reports whether a and b say the same, whichever release each fix moves to.
func same(a, b []Affected) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i].Package != b[i].Package || !slices.Equal(a[i].Versions, b[i].Versions) ||
			!slices.EqualFunc(a[i].Ranges, b[i].Ranges,
				func(r, s Range) bool { return r.same(&s) }) {
			return false
		}
	}

	return true
}

// same reports whether r and s say the same, whichever release each fix moves to.
func (r *Range) same(s *Range) bool {
	return r.Type == s.Type && slices.EqualFunc(r.Events, s.Events, func(e, f Event) bool {
		return e.recorded() == f.recorded()
	})
}

// recorded returns e as osv.dev has it: a fix where the range ends.
func (e Event) recorded() Event {
	if e.Ends != "" {
		e.Fixed, e.Ends = e.Ends, ""
	}

	return e
}

// releases returns where a fix of had moves to another release than the same one of v, or "",
// and what may have changed since c was made. Both say the same otherwise.
func (c *Copy) releases(ctx context.Context, had, v *Vulnerability) (
	says, since string, err error,
) {
	for _, m := range moves(c.covered(had), c.covered(v)) {
		if m.had == m.now {
			continue
		}

		wrong, err := c.wrong(ctx, m)
		if wrong != "" || err != nil {
			return wrong, "", err
		}

		excused, err := c.moved(ctx, m)
		if err != nil {
			return "", "", err
		}

		says = fmt.Sprintf("moves %s from what %s fixes to %s, and it would now be to %s", m.name,
			m.fix, cmp.Or(m.had, "no release"), cmp.Or(m.now, "none"))
		if !excused {
			return says, "", nil
		}

		since = anyRelease
	}

	return says, since, nil
}

// wrong returns why the release of m that the copy has never was one to move to, or "" when it
// may have been, as none may.
func (c *Copy) wrong(ctx context.Context, m move) (string, error) {
	if m.had == "" {
		return "", nil
	}

	says := fmt.Sprintf("moves %s from what %s fixes to %s, ", m.name, m.fix, m.had)

	switch n, err := c.compare(m.name, m.had, m.fix); {
	case err != nil:
		return "", err
	case n < 0:
		return says + "which is below it", nil
	}

	has, err := c.Release(ctx, m.name, m.had)
	if err != nil {
		return "", fmt.Errorf("the release %s of %s: %w", m.had, m.name, err)
	}

	if !has.Out {
		return says + "which is no release", nil
	}

	return "", nil
}

// moved reports whether the release of m may have changed as it did since c was made. It goes
// to a lower release, or to one at all, when that came out since, and to a higher one, or to
// none, when the one it had was withdrawn.
func (c *Copy) moved(ctx context.Context, m move) (bool, error) {
	up := m.had != ""

	if up && m.now != "" {
		n, err := c.compare(m.name, m.had, m.now)
		if err != nil {
			return false, err
		}

		up = n < 0
	}

	of := m.now
	if up {
		of = m.had
	}

	has, err := c.Release(ctx, m.name, of)
	if err != nil {
		return false, fmt.Errorf("the release %s of %s: %w", of, m.name, err)
	}

	if up {
		return has.Withdrawn, nil
	}

	return has.At.IsZero() || !has.At.Before(c.Made), nil
}

// A move is the release that a fix of the package name moves to, "" for none: the one that a
// copy had, and the one of now.
type move struct{ name, fix, had, now string }

// moves returns the move of each fix of had and now, which are the same but for those.
func moves(had, now []Affected) []move {
	var out []move

	for i := range had {
		for j, r := range had[i].Ranges {
			if !r.versions() {
				continue
			}

			for k, e := range r.Events {
				if e.fix() != "" {
					out = append(out, move{
						name: had[i].Package.Name, fix: e.fix(), had: e.release(),
						now: now[i].Ranges[j].Events[k].release(),
					})
				}
			}
		}
	}

	return out
}

// orNothing returns what bounds say, as a message has it.
func orNothing(bounds []string) string {
	if len(bounds) == 0 {
		return "nothing"
	}

	return strings.Join(bounds, " ")
}

// said returns what affected says of each package, by name, for a message: the bounds of its
// ranges, and the versions it names, sorted.
func said(affected []Affected) map[string][]string {
	out := map[string][]string{}

	for i := range affected {
		a := &affected[i]
		says := out[a.Package.Name]

		for _, version := range a.Versions {
			says = append(says, "="+version)
		}

		for _, r := range a.Ranges {
			says = append(says, bounds(r))
		}

		slices.Sort(says)
		out[a.Package.Name] = says
	}

	return out
}

// bounds returns the events of r in one word, all that each says, a fix where the range ends.
func bounds(r Range) string {
	events := make([]string, 0, len(r.Events))

	for _, e := range r.Events {
		var says strings.Builder

		for _, bound := range [][2]string{
			{">=", e.Introduced}, {"<=", e.LastAffected}, {"<", e.fix()},
		} {
			if bound[1] != "" {
				says.WriteString(bound[0] + bound[1])
			}
		}

		events = append(events, says.String())
	}

	says := strings.Join(events, ",")
	if !r.versions() {
		return r.Type + ":" + says
	}

	return says
}
