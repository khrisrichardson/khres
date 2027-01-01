// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marked

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// OSV is an ecosystem whose vulnerabilities osv.dev knows, such as npm's.
type OSV struct {
	// Ecosystem is osv.dev's name of it.
	Ecosystem string
	// Packages are its packages.
	Packages Packages
	// Order orders the versions of a package, and fails on what is not one version, as a
	// range. An ecosystem whose versions are semantic ones has none.
	Order osv.Order
	// Releases returns every version that the registry has of the package name, none when
	// it has no such package.
	Releases func(ctx context.Context, name string) ([]Release, error)
	// Locks returns the packages that version of the package name locks, by name, each with
	// the versions of it, and false when it publishes no lock. An ecosystem whose packages
	// publish none has no Locks.
	Locks func(ctx context.Context, client *http.Client, name, version string) (
		locked map[string][]string, ok bool, err error)
	// TakesWithdrawn is whether the registry still serves a withdrawn release to whoever
	// asks for it, as npm's does a deprecated one.
	TakesWithdrawn bool
}

// Release is a version of a package.
type Release struct {
	Version string
	// Withdrawn is whether its publisher says not to use it.
	Withdrawn bool
	// Early is whether it is a pre-release, where the ecosystem has an Order of its own. No pin
	// is raised to one. A semantic version says so itself, and the workspace's rules decide.
	Early bool
	// Published is when it was published, or the zero time when the registry doesn't say.
	Published time.Time
}

// Section is what the advisories file has of an OSV.
type Section struct {
	// Modified is when osv.dev last modified any of Vulnerabilities.
	Modified string `json:"modified"`
	// Vulnerabilities are osv.dev's records of each vulnerability of a pinned package,
	// each with only its ranges of the pinned ones, every fix a version to move to. A
	// range whose own fix is none ends there all the same.
	Vulnerabilities []*osv.Vulnerability `json:"vulnerabilities"`
	// Locked are the packages that each pinned version locks, by name, each with the
	// versions of it, by <name>@<version> of the pinned one: none for a version that
	// publishes no lock. A published version does not change, so nor does what it locks.
	Locked map[string]map[string][]string `json:"locked,omitempty"`
}

// Fetch returns the Section of pinned and of what they lock, read through client from
// osv.dev.
func (o *OSV) Fetch(
	ctx context.Context, client *http.Client, pinned map[string][]string,
) (json.RawMessage, error) {
	locked := map[string]map[string][]string{}

	if o.Locks != nil {
		var err error
		if locked, err = o.locked(ctx, client, pinned); err != nil {
			return nil, err
		}
	}

	covered := advisories.Join(slices.AppendSeq(
		[]map[string][]string{pinned}, maps.Values(locked))...)

	pkgs := make([]osv.Package, 0, len(covered))
	for _, name := range slices.Sorted(maps.Keys(covered)) {
		pkgs = append(pkgs, osv.Package{Ecosystem: o.Ecosystem, Name: name})
	}

	found, err := osv.Vulnerabilities(ctx, client, pkgs)
	if err != nil {
		return nil, err
	}

	section, err := o.trimmed(ctx, found, covered)
	if err != nil {
		return nil, err
	}

	section.Locked = locked

	encoded, err := json.Marshal(section)
	if err != nil {
		return nil, fmt.Errorf("encode the vulnerabilities: %w", err)
	}

	return encoded, nil
}

// Brings returns the packages that the pinned versions of section, which Fetch returned,
// lock, sorted.
func (o *OSV) Brings(section json.RawMessage) ([]string, error) {
	var known Section
	if err := json.Unmarshal(section, &known); err != nil {
		return nil, fmt.Errorf("parse the %s advisories: %w", o.Ecosystem, err)
	}

	return slices.Sorted(maps.Keys(
		advisories.Join(slices.Collect(maps.Values(known.Locked))...))), nil
}

// Unread returns the versions that the vulnerabilities of section, which Fetch returned, name
// one by one and o's Order can't read, each as the package, the version and the vulnerability.
// A pin is of one only when it is written the same. It returns each package too that a
// vulnerability names no version of, as one whose record has commits alone: no pin is of it.
func (o *OSV) Unread(section json.RawMessage) ([]string, error) {
	var known Section
	if err := json.Unmarshal(section, &known); err != nil {
		return nil, fmt.Errorf("parse the %s advisories: %w", o.Ecosystem, err)
	}

	var unread []string

	for _, v := range known.Vulnerabilities {
		for _, a := range v.Affected {
			if len(a.Ranges) == 0 && len(a.Versions) == 0 {
				unread = append(unread, fmt.Sprintf("%s (no version named) of %s", a.Package.Name, v.ID))
			}

			for _, version := range a.Versions {
				if o.Order != nil && o.isVersion(version) != nil {
					unread = append(unread, fmt.Sprintf("%s %s of %s", a.Package.Name, version, v.ID))
				}
			}
		}
	}

	return unread, nil
}

// RaiseWithin returns what Packages.Raise does of file by section, which Fetch returned:
// each pin that a vulnerability affects moves to the smallest version that none does, or
// that the fewest do when none is free of them. None goes to a version that a vulnerability
// names alone, as the record of a malicious release does. It fails on a pin of anything but
// one version, as a range or a tag, which no advisory can be compared with.
func (o *OSV) RaiseWithin(
	ctx context.Context, section json.RawMessage, file *advisories.File, keeps advisories.Keeps,
) (string, []advisories.Held, error) {
	var known Section
	if err := json.Unmarshal(section, &known); err != nil {
		return "", nil, fmt.Errorf("parse the %s advisories: %w", o.Ecosystem, err)
	}

	at := func(name, version string) osv.Package {
		return osv.Package{Ecosystem: o.Ecosystem, Name: name, Version: version}
	}

	unnamed := func(pin *advisories.Pin, version string) string {
		why, err := o.Order.Refusal(at(pin.Name, version), known.Vulnerabilities)
		if err != nil {
			return err.Error()
		}

		if why != "" || keeps == nil {
			return why
		}

		return keeps(pin, version)
	}

	raised, held, err := o.Packages.Raise(ctx, file, unnamed, func(
		name, version string, allowed func(version string) bool,
	) (string, []string, error) {
		if err := o.isVersion(version); err != nil {
			return "", nil, err
		}

		p := at(name, version)

		var err error
		if p.Version, err = o.Order.FixWithin(p, known.Vulnerabilities, allowed); err != nil {
			return "", nil, err
		}

		left, err := o.Order.Affecting(p, known.Vulnerabilities)

		return p.Version, left, err
	})
	if err != nil {
		return "", nil, err
	}

	for i := range held {
		if held[i].Fix != "" {
			continue
		}

		if err := o.left(&held[i], known.Vulnerabilities); err != nil {
			return "", nil, err
		}
	}

	return raised, held, nil
}

// RegisterOrder registers the order of the values of the setters that name one of o's
// packages, and of its pins that no setter names. It is the order that its advisories go by, so
// a floor may raise each to its fix.
func (o *OSV) RegisterOrder() {
	khrespins.RegisterOrder(func(setter string) bool {
		purl, err := setter, error(nil)
		if !strings.HasPrefix(setter, "pkg:") {
			purl, err = khrespins.Purl(setter)
		}

		if err == nil {
			purl, err = marker.Canonical(purl)
		}

		return err == nil && o.Packages.Marks(purl)
	}, func(a, b string) (int, error) {
		for _, version := range []string{a, b} {
			if err := o.isVersion(version); err != nil {
				return 0, err
			}
		}

		if o.Order != nil {
			return o.Order(a, b)
		}

		return Compare(a, b), nil
	})
}

// left says in held, a pin that no version frees of every one of vulns, which of them name its
// version alone, and which versions are free of some.
func (o *OSV) left(held *advisories.Held, vulns []*osv.Vulnerability) error {
	p := osv.Package{Ecosystem: o.Ecosystem, Name: held.Pin.Name, Version: held.Version}

	var err error
	if held.Named, err = o.Order.Naming(p, vulns); err != nil {
		return err
	}

	trades, err := o.Order.Trades(p, vulns)
	for _, t := range trades {
		held.Trades = append(held.Trades, advisories.Trade(t))
	}

	return err
}

// locked returns what each version of pinned locks, by <name>@<version>, as Locks says.
func (o *OSV) locked(
	ctx context.Context, client *http.Client, pinned map[string][]string,
) (map[string]map[string][]string, error) {
	out := map[string]map[string][]string{}

	for _, name := range slices.Sorted(maps.Keys(pinned)) {
		for _, version := range pinned[name] {
			locked, ok, err := o.Locks(ctx, client, name, version)
			if err != nil {
				return nil, fmt.Errorf("what %s %s locks: %w", name, version, err)
			}

			if !ok {
				locked = nil
			}

			out[name+"@"+version] = locked
		}
	}

	return out, nil
}

// trimmed returns found, each vulnerability once, sorted by ID, with only its ranges of the
// packages of pinned, each fix as release returns it, and the versions it names outside them.
func (o *OSV) trimmed(
	ctx context.Context, found map[osv.Package][]*osv.Vulnerability, pinned map[string][]string,
) (*Section, error) {
	byID := map[string]*osv.Vulnerability{}

	for _, vulns := range found {
		for _, v := range vulns {
			byID[v.ID] = v
		}
	}

	section := &Section{Vulnerabilities: []*osv.Vulnerability{}}
	releases := map[string][]Release{}

	for _, id := range slices.Sorted(maps.Keys(byID)) {
		v := byID[id]
		kept := &osv.Vulnerability{ID: v.ID, Modified: v.Modified}

		for _, a := range v.Affected {
			name := a.Package.Name
			if a.Package.Ecosystem != o.Ecosystem || len(pinned[name]) == 0 {
				continue
			}

			if _, ok := releases[name]; !ok {
				var err error
				if releases[name], err = o.Releases(ctx, name); err != nil {
					return nil, fmt.Errorf("the releases of %s: %w", name, err)
				}
			}

			var err error
			if a.Versions, err = o.Order.Unranged(&a); err != nil {
				return nil, fmt.Errorf("%s: %w", id, err)
			}

			if a.Ranges, err = o.released(a.Ranges, releases[name]); err != nil {
				return nil, fmt.Errorf("%s: the fix of %s: %w", id, name, err)
			}

			kept.Affected = append(kept.Affected, a)
		}

		if len(kept.Affected) > 0 {
			section.Vulnerabilities = append(section.Vulnerabilities, kept)
			section.Modified = max(section.Modified, v.Modified)
		}
	}

	return section, nil
}

// commits is the type of a range of Git commits, which says nothing of versions.
const commits = "GIT"

// released returns those of ranges that are of versions, with each fix as release returns it,
// each still ending where it did.
func (o *OSV) released(ranges []osv.Range, releases []Release) ([]osv.Range, error) {
	out := make([]osv.Range, 0, len(ranges))

	for _, r := range ranges {
		if r.Type == commits {
			continue
		}

		of := osv.Range{Type: r.Type}

		for _, e := range r.Events {
			if e.Fixed != "" {
				release, err := o.release(e.Fixed, releases)
				if err != nil {
					return nil, err
				}

				e = e.FixedBy(release)
			}

			of.Events = append(of.Events, e)
		}

		out = append(out, of)
	}

	return out, nil
}

// release returns the version of releases to move to for fix, a version that an advisory
// names: fix itself, or when its publisher withdrew it, the next release of its major
// version in good standing, or of any where the ecosystem has an Order, which knows no major
// version. With none, it is fix all the same where the registry still
// serves it, and otherwise "", as for a version that the registry never had.
func (o *OSV) release(fix string, releases []Release) (string, error) {
	if o.Order != nil {
		return o.ordered(fix, releases)
	}

	i := slices.IndexFunc(releases, func(r Release) bool { return Compare(r.Version, fix) == 0 })
	if i < 0 {
		return "", nil
	}

	if !releases[i].Withdrawn {
		return fix, nil
	}

	next := ""

	for _, r := range releases {
		if r.Withdrawn || semver.Prerelease(canonical(r.Version)) != "" ||
			semver.Major(canonical(r.Version)) != semver.Major(canonical(fix)) ||
			Compare(r.Version, fix) < 0 {
			continue
		}

		if next == "" || Compare(r.Version, next) < 0 {
			next = r.Version
		}
	}

	if next == "" && o.TakesWithdrawn {
		return fix, nil
	}

	return next, nil
}

// ordered is release by o's Order, past a fix that is a pre-release too: no rule of the
// workspace could tell. A release that the Order can't read is none to move to.
func (o *OSV) ordered(fix string, releases []Release) (string, error) {
	if err := o.isVersion(fix); err != nil {
		return "", err
	}

	out, serves, next := false, false, ""

	for _, r := range releases {
		n, err := o.Order(r.Version, fix)

		switch {
		case err != nil || n < 0:
			continue
		case n == 0:
			out, serves = true, o.TakesWithdrawn && !r.Early
		}

		if r.Withdrawn || r.Early || next != "" && !o.below(r.Version, next) {
			continue
		}

		next = r.Version
	}

	switch {
	case !out:
		return "", nil
	case next == "" && serves:
		return fix, nil
	}

	return next, nil
}

// below reports whether a is below b, two versions that o's Order reads.
func (o *OSV) below(a, b string) bool {
	n, err := o.Order(a, b)

	return err == nil && n < 0
}

// RegisterOrder registers the order of the values of the setters that name one of p, whose
// versions are semantic ones, so a floor may raise them.
func RegisterOrder(p Packages) { (&OSV{Packages: p}).RegisterOrder() }

// isVersion returns an error unless version is one that o's Order reads, or without one a
// semantic version with all three of its numbers: npm and Cargo read 1.0 as a range.
func (o *OSV) isVersion(version string) error {
	if o.Order != nil {
		if _, err := o.Order(version, version); err != nil {
			return fmt.Errorf("%q is no version of %s: %w", version, o.Ecosystem, err)
		}

		return nil
	}

	v := canonical(version)
	if !semver.IsValid(v) || semver.Canonical(v) != strings.TrimSuffix(v, semver.Build(v)) {
		return fmt.Errorf("%q is not one semantic version, as 1.2.3 is", version)
	}

	return nil
}

// Compare orders two semantic versions, each with or without a leading v.
func Compare(a, b string) int {
	return semver.Compare(canonical(a), canonical(b))
}

// canonical returns version with the leading v that x/mod/semver reads.
func canonical(version string) string { return "v" + strings.TrimPrefix(version, "v") }
