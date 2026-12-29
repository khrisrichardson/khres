// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
)

// securityDatabase is Wolfi's security database: for each package, the
// version that fixes each advisory.
const securityDatabase = "https://packages.wolfi.dev/os/security.json"

// securityLimit bounds Wolfi's security database, 4 MB in December 2026.
const securityLimit = 64 << 20

// advisoriesName keys Wolfi's section of the advisories file.
const advisoriesName = "wolfi"

// AdvisoryFiles are the files that may pin Wolfi packages: every one with a marked pin.
var AdvisoryFiles = marked.Files

// AdvisoryFloors are what Wolfi's source raises of AdvisoryFiles.
var AdvisoryFloors = marked.Floors

// packages are Wolfi's, as marked pins name them.
var packages = marked.Packages(Pinned)

//nolint:gochecknoinits // an owner registers its source in init, as a database/sql driver does
func init() {
	advisories.Register(&advisories.Source{
		Name:        advisoriesName,
		Files:       marked.Files,
		Find:        packages.Find,
		Outputs:     marked.Floors,
		Marks:       packages.Marks,
		Pinned:      packages.Pinned,
		Fetch:       fetchFixes,
		RaiseWithin: raisePins,
	})
}

// fixes is Wolfi's section of the advisories file: the fixes of the pinned
// packages, as of Modified, when Wolfi last modified its security database,
// for each package, by name, the advisories each version fixes, by version.
type fixes struct {
	Modified string                         `json:"modified"`
	Packages map[string]map[string][]string `json:"packages"`
}

// fetchFixes returns Wolfi's section of the advisories file: the fixes the
// security database lists for pinned, read through client.
func fetchFixes(
	ctx context.Context, client *http.Client, pinned map[string][]string,
) (json.RawMessage, error) {
	body, header, err := fetch.Get(ctx, client, securityDatabase, nil, securityLimit)
	if err != nil {
		return nil, err
	}

	packages, err := securityFixes(body, pinned)
	if err != nil {
		return nil, err
	}

	encoded, err := json.Marshal(fixes{Modified: header.Get("Last-Modified"), Packages: packages})
	if err != nil {
		return nil, fmt.Errorf("encode the fixes: %w", err)
	}

	return encoded, nil
}

// securityFixes returns, of database, Wolfi's security database, the fixes of each
// package of pinned: by package, the advisories each version fixes, by
// version. A package's "0" lists the advisories that never affected it, so it
// is left out.
func securityFixes(
	database []byte, pinned map[string][]string,
) (map[string]map[string][]string, error) {
	var db struct {
		Packages []struct {
			Pkg struct {
				Name     string              `json:"name"`
				Secfixes map[string][]string `json:"secfixes"`
			} `json:"pkg"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(database, &db); err != nil {
		return nil, fmt.Errorf("parse %s: %w", securityDatabase, err)
	}

	out := map[string]map[string][]string{}

	for _, p := range db.Packages {
		if _, ok := pinned[p.Pkg.Name]; !ok {
			continue
		}

		for version, ids := range p.Pkg.Secfixes {
			if version == "0" {
				continue
			}

			if out[p.Pkg.Name] == nil {
				out[p.Pkg.Name] = map[string][]string{}
			}

			out[p.Pkg.Name][version] = slices.Sorted(slices.Values(ids))
		}
	}

	return out, nil
}

// raisePins returns what file holds with each Wolfi pin whose package the section's
// fixes list moved to the highest fix above it that keeps lets it go to, as Floor
// decides, and each pin that keeps holds below a higher one.
func raisePins(
	ctx context.Context, section json.RawMessage, file *advisories.File, keeps advisories.Keeps,
) (string, []advisories.Held, error) {
	var f fixes
	if err := json.Unmarshal(section, &f); err != nil {
		return "", nil, fmt.Errorf("parse Wolfi's advisories: %w", err)
	}

	return raised(ctx, file, f.Packages, keeps)
}

// raised returns what file holds with each Wolfi pin whose package fixes lists, by
// package and version, moved to the highest of those versions above it that keeps lets
// it go to, as Floor decides, and each pin that keeps holds below a higher one. A pin at
// or above every fix stays.
func raised(
	ctx context.Context, file *advisories.File, fixes map[string]map[string][]string,
	keeps advisories.Keeps,
) (string, []advisories.Held, error) {
	return packages.Raise(ctx, file, keeps, func(
		name, version string, allowed func(version string) bool,
	) (string, []string, error) {
		return floorWithin(version, fixes[name], allowed)
	})
}

// floorWithin returns the highest of fixes, the advisories each version of a package
// fixes, that allowed takes, or version when none is above it, and the advisories that
// only a higher one fixes.
func floorWithin(
	version string, fixes map[string][]string, allowed func(version string) bool,
) (to string, left []string, err error) {
	versions := slices.Sorted(maps.Keys(fixes))

	to, err = Floor(version, slices.DeleteFunc(slices.Clone(versions),
		func(v string) bool { return !allowed(v) }))
	if err != nil {
		return "", nil, err
	}

	for _, fix := range versions {
		order, err := CompareVersions(fix, to)
		if err != nil {
			return "", nil, err
		}

		if order > 0 {
			left = append(left, fixes[fix]...)
		}
	}

	slices.Sort(left)

	return to, slices.Compact(left), nil
}
