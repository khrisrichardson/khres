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

// OSV is an ecosystem whose packages have semantic versions and whose vulnerabilities
// osv.dev knows, such as npm's.
type OSV struct {
	// Ecosystem is osv.dev's name of it.
	Ecosystem string
	// Packages are its packages.
	Packages Packages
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
		why := osv.Refusal(at(pin.Name, version), known.Vulnerabilities)
		if why != "" || keeps == nil {
			return why
		}

		return keeps(pin, version)
	}

	raised, held, err := o.Packages.Raise(ctx, file, unnamed, func(
		name, version string, allowed func(version string) bool,
	) (string, []string, error) {
		if err := isVersion(version); err != nil {
			return "", nil, err
		}

		p := at(name, version)
		p.Version = osv.FixWithin(p, known.Vulnerabilities, allowed)

		return p.Version, osv.Affecting(p, known.Vulnerabilities), nil
	})

	for i := range held {
		if held[i].Fix == "" {
			p := at(held[i].Pin.Name, held[i].Version)
			held[i].Named = osv.Naming(p, known.Vulnerabilities)

			for _, t := range osv.Trades(p, known.Vulnerabilities) {
				held[i].Trades = append(held[i].Trades, advisories.Trade(t))
			}
		}
	}

	return raised, held, err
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

			a.Versions = a.Unranged()
			a.Ranges = o.released(a.Ranges, releases[name])
			kept.Affected = append(kept.Affected, a)
		}

		if len(kept.Affected) > 0 {
			section.Vulnerabilities = append(section.Vulnerabilities, kept)
			section.Modified = max(section.Modified, v.Modified)
		}
	}

	return section, nil
}

// released returns ranges with each fix as release returns it, each still ending where it
// did.
func (o *OSV) released(ranges []osv.Range, releases []Release) []osv.Range {
	out := make([]osv.Range, len(ranges))

	for i, r := range ranges {
		out[i] = osv.Range{Type: r.Type}

		for _, e := range r.Events {
			if e.Fixed != "" {
				e = e.FixedBy(o.release(e.Fixed, releases))
			}

			out[i].Events = append(out[i].Events, e)
		}
	}

	return out
}

// release returns the version of releases to move to for fix, a version that an advisory
// names: fix itself, or when its publisher withdrew it, the next release of its major
// version in good standing. With none, it is fix all the same where the registry still
// serves it, and otherwise "", as for a version that the registry never had.
func (o *OSV) release(fix string, releases []Release) string {
	i := slices.IndexFunc(releases, func(r Release) bool { return Compare(r.Version, fix) == 0 })
	if i < 0 {
		return ""
	}

	if !releases[i].Withdrawn {
		return fix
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
		return fix
	}

	return next
}

// RegisterOrder registers the order of the values of the setters that name one of p, whose
// versions are semantic ones, so a floor may raise them.
func RegisterOrder(p Packages) {
	khrespins.RegisterOrder(func(setter string) bool {
		purl, err := khrespins.Purl(setter)
		if err != nil {
			return false
		}

		if purl, err = marker.Canonical(purl); err != nil {
			return false
		}

		return p.Marks(purl)
	}, func(a, b string) (int, error) {
		for _, version := range []string{a, b} {
			if err := isVersion(version); err != nil {
				return 0, err
			}
		}

		return Compare(a, b), nil
	})
}

// isVersion returns an error unless version is one semantic version with all three of its
// numbers: npm and Cargo read 1.0 as a range.
func isVersion(version string) error {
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
