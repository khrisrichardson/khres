// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// repository is where Wolfi's packages are, with its security database: for each package, the
// version that fixes each advisory. The update policy may name another in its place.
const (
	repository       = hosts.WolfiRepository
	securityDatabase = "/security.json"
)

// securityLimit bounds Wolfi's security database, 4 MB in December 2026.
const securityLimit = 64 << 20

// The databases that list fixes, as a finding names them.
const (
	fromSecurity = "security.json"
	fromOSV      = "osv.dev"
	fromBoth     = fromOSV + " and " + fromSecurity
)

// neverAffected is the version at which both databases list the advisories that never
// affected a package.
const neverAffected = "0"

// Fixes are the versions of Wolfi's packages that fix advisories, as two databases list
// them: osv.dev and Wolfi's own security database. Each has fixes that the other lacks:
// osv.dev names a package that is built from another's source, as libstdc++ is from gcc's,
// and the security database lists some that osv.dev has no record of.
type Fixes struct {
	// Modified is when Wolfi last modified its security database.
	Modified string `json:"modified"`
	// Packages are, for each package, by name, the advisories that each version fixes, by
	// version. One that the databases say different versions fix is at each of them.
	Packages map[string]map[string][]string `json:"packages"`
	// Unpublished are, by package and version, the fixes above a pin that Wolfi's index
	// does not have, so no pin can be moved to one.
	Unpublished map[string]map[string]Unpublished `json:"unpublished,omitempty"`
}

// Unpublished is a fix that Wolfi's index does not have.
type Unpublished struct {
	// Next is the smallest version above the fix that the index has, or "" when it has
	// none.
	Next string `json:"next,omitempty"`
	// Source names the database that lists the fix.
	Source string `json:"source"`
}

// Above is what fixes a version of a package.
type Above struct {
	// Advisories are the IDs of those that a later version fixes, sorted.
	Advisories []string
	// Version fixes them all, or is "" when there are none.
	Version string
	// Why says why no pin can move to Version, or is "" when one can.
	Why string
}

// FetchFixes returns the fixes of the packages of pinned, by name, each with the versions
// pinned, read through client, and Wolfi's own from the repository that the update policy of
// ctx names, or else from Wolfi. It fails when either database can't be read: what the other
// lists is not all that is known.
func FetchFixes(
	ctx context.Context, client *http.Client, pinned map[string][]string,
) (*Fixes, error) {
	from := repository
	if mirror, ok := policy.RegistryFor(ctx, "pkg:apk/wolfi/any"); ok {
		from = mirror
	}

	body, header, err := fetch.Get(ctx, client, from+securityDatabase, nil, securityLimit)
	if err != nil {
		return nil, err
	}

	security, err := securityFixes(body)
	if err != nil {
		return nil, fmt.Errorf("%s%s: %w", from, securityDatabase, err)
	}

	fixes := &Fixes{
		Modified: header.Get("Last-Modified"), Packages: map[string]map[string][]string{},
	}
	sources := map[string]map[string]string{}

	for _, name := range slices.Sorted(maps.Keys(pinned)) {
		records, recordsErr := osv.OfPackage(ctx, client, osv.Wolfi, name)
		if recordsErr != nil {
			return nil, fmt.Errorf("the advisories of %s: %w", name, recordsErr)
		}

		if joined, from := join(security[name], recordFixes(name, records)); len(joined) > 0 {
			fixes.Packages[name], sources[name] = joined, from
		}
	}

	if fixes.Unpublished, err = unpublished(ctx, client, from, pinned, sources); err != nil {
		return nil, err
	}

	return fixes, nil
}

// securityFixes returns the fixes that database, Wolfi's security database, lists: by
// package, the advisories each version fixes, by version.
func securityFixes(database []byte) (map[string]map[string][]string, error) {
	var db struct {
		Packages []struct {
			Pkg struct {
				Name     string              `json:"name"`
				Secfixes map[string][]string `json:"secfixes"`
			} `json:"pkg"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(database, &db); err != nil {
		return nil, fmt.Errorf("parse the security database: %w", err)
	}

	if len(db.Packages) == 0 {
		return nil, errors.New("the security database lists no package")
	}

	out := make(map[string]map[string][]string, len(db.Packages))
	for _, p := range db.Packages {
		out[p.Pkg.Name] = p.Pkg.Secfixes
	}

	return out, nil
}

// recordFixes returns, by version, those of records, osv.dev's of the Wolfi package name,
// that each version fixes, a record once for each of its ranges that says so. One that no
// version fixes is at none.
func recordFixes(name string, records []*osv.Vulnerability) map[string][]*osv.Vulnerability {
	out := map[string][]*osv.Vulnerability{}

	for _, record := range records {
		for _, a := range record.Affected {
			if a.Package.Ecosystem != osv.Wolfi || a.Package.Name != name {
				continue
			}

			for _, r := range a.Ranges {
				for _, e := range r.Events {
					if e.Fixed != "" {
						out[e.Fixed] = append(out[e.Fixed], record)
					}
				}
			}
		}
	}

	return out
}

// join returns the advisories that each version of a package fixes, by version, as security,
// the security database's, or records, osv.dev's, says, and which of the two list each
// version. Each ID is at a version once, and a record of an advisory that security has there
// adds none.
// What never affected the package is left out of each alone, so neither cancels a fix that
// the other lists.
func join(
	security map[string][]string, records map[string][]*osv.Vulnerability,
) (fixes map[string][]string, sources map[string]string) {
	fixes, sources = map[string][]string{}, map[string]string{}

	for version, ids := range security {
		if version != neverAffected && len(ids) > 0 {
			fixes[version], sources[version] = slices.Clone(ids), fromSecurity
		}
	}

	for version, at := range records {
		if version == neverAffected {
			continue
		}

		sources[version] = fromOSV
		if len(fixes[version]) > 0 {
			sources[version] = fromBoth
		}

		for _, record := range at {
			if !slices.ContainsFunc(security[version], func(id string) bool {
				return slices.Contains(record.Upstream, id)
			}) {
				fixes[version] = append(fixes[version], record.ID)
			}
		}
	}

	for version, ids := range fixes {
		slices.Sort(ids)
		fixes[version] = slices.Compact(ids)
	}

	return fixes, sources
}

// Above returns what fixes version of the package name.
func (f *Fixes) Above(name, version string) (Above, error) {
	to, _, err := f.floor(name, version, func(string) bool { return true })
	if err != nil || to == version {
		return Above{}, err
	}

	ids, err := f.fixedAbove(name, version)

	return Above{Advisories: ids, Version: to, Why: f.unpublished(name, to)}, err
}

// floor returns the highest version that fixes an advisory of the package name and that
// allowed takes, or version when none is above it, as Floor decides, and the advisories that
// only a higher one fixes. For a fix that Wolfi's index does not have, it is the next version
// that the index has, if any.
func (f *Fixes) floor(
	name, version string, allowed func(version string) bool,
) (to string, left []string, err error) {
	var versions []string

	for fix := range f.Packages[name] {
		if next := f.Unpublished[name][fix].Next; next != "" {
			fix = next
		}

		if allowed(fix) {
			versions = append(versions, fix)
		}
	}

	slices.Sort(versions)

	if to, err = Floor(version, versions); err != nil {
		return "", nil, err
	}

	left, err = f.fixedAbove(name, to)

	return to, left, err
}

// fixedAbove returns the advisories of the package name that only a version above version
// fixes, sorted.
func (f *Fixes) fixedAbove(name, version string) ([]string, error) {
	var ids []string

	for _, fix := range slices.Sorted(maps.Keys(f.Packages[name])) {
		order, err := CompareVersions(fix, version)
		if err != nil {
			return nil, err
		}

		if order > 0 {
			ids = append(ids, f.Packages[name][fix]...)
		}
	}

	slices.Sort(ids)

	return slices.Compact(ids), nil
}

// unpublished returns why no pin of the package name can move to version, which floor
// returned, or "" when one can.
func (f *Fixes) unpublished(name, version string) string {
	missing, ok := f.Unpublished[name][version]
	if !ok {
		return ""
	}

	return fmt.Sprintf("Wolfi's index has neither that version of %s nor a later one: "+
		"%s, which lists it, may be wrong", name, missing.Source)
}
