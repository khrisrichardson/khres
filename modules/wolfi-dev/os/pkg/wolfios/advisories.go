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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// securityDatabase is Wolfi's security database: for each package, the
// version that fixes each advisory.
const securityDatabase = "https://packages.wolfi.dev/os/security.json"

// securityLimit bounds Wolfi's security database, 4 MB in December 2026.
const securityLimit = 64 << 20

// advisoriesName keys Wolfi's section of the advisories file.
const advisoriesName = "wolfi"

// AdvisoryFiles are the files that pin Wolfi packages: those a module pins its tools
// in, in YAML and in Go.
var AdvisoryFiles = khrespins.ModuleFiles

// AdvisoryFloors are what Wolfi's source raises of AdvisoryFiles: the values
// of their pins, as a floor, which the pins' owner chooses.
var AdvisoryFloors = []declaration.Output{
	{
		Kind: declaration.Shared, Floor: true, Paths: []string{"**/" + khrespins.EnvFile},
		Part: khrespins.SourceSetters(),
	},
	{
		Kind: declaration.Shared, Floor: true, Paths: []string{"**/" + khrespins.GoFile},
		Part: khrespins.GoPins(),
	},
}

//nolint:gochecknoinits // an owner registers its source in init, as a database/sql driver does
func init() {
	advisories.Register(&advisories.Source{
		Name:    advisoriesName,
		Files:   AdvisoryFiles,
		Outputs: AdvisoryFloors,
		Pinned:  pinnedVersions,
		Fetch:   fetchFixes,
		Raise:   raisePins,
	})
}

// fixes is Wolfi's section of the advisories file: the fixes of the pinned
// packages, as of Modified, when Wolfi last modified its security database,
// for each package, by name, the advisories each version fixes, by version.
type fixes struct {
	Modified string                         `json:"modified"`
	Packages map[string]map[string][]string `json:"packages"`
}

// pinnedVersions returns the Wolfi packages the AdvisoryFiles of source pin,
// by name, each with the versions they pin, sorted.
func pinnedVersions(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	var files []string

	for _, pattern := range AdvisoryFiles {
		matched, err := source.Glob(ctx, pattern)
		if err != nil {
			return nil, err
		}

		files = append(files, matched...)
	}

	pinned := map[string][]string{}

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		pins, err := pinsIn(ctx, file, contents)
		if err != nil {
			return nil, err
		}

		for i := range pins {
			name, _ := Pinned(&pins[i])
			if version := pins[i].Version; !slices.Contains(pinned[name], version) {
				pinned[name] = append(pinned[name], version)
				slices.Sort(pinned[name])
			}
		}
	}

	return pinned, nil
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

// raisePins returns contents, the file name, with each Wolfi pin whose package the
// section's fixes list moved to the highest fix above it, as Floor decides.
func raisePins(section json.RawMessage, name, contents string) (string, error) {
	var f fixes
	if err := json.Unmarshal(section, &f); err != nil {
		return "", fmt.Errorf("parse Wolfi's advisories: %w", err)
	}

	return raised(name, contents, f.Packages)
}

// raised returns contents, the file name, with each Wolfi pin whose package fixes
// lists, by package and version, moved to the highest of those versions
// above it, as Floor decides. A pin at or above every fix stays.
func raised(name, contents string, fixes map[string]map[string][]string) (string, error) {
	pins, err := pinsIn(context.Background(), name, contents)
	if err != nil {
		return "", err
	}

	var moved []marker.Pin

	for i := range pins {
		of, _ := Pinned(&pins[i])

		versions := fixes[of]
		if len(versions) == 0 {
			continue
		}

		to, err := Floor(pins[i].Version, slices.Sorted(maps.Keys(versions)))
		if err != nil {
			return "", fmt.Errorf("%s: %w", of, err)
		}

		if to != pins[i].Version {
			pins[i].Version = to
			moved = append(moved, pins[i])
		}
	}

	if len(moved) == 0 {
		return contents, nil
	}

	return marker.Write(name, contents, moved)
}

// pinsIn returns the Wolfi packages contents, the file name, pins, in the order of its
// lines. It fails as pins.Marked does, as on a setter with no marker beside it, whose
// pin nothing would raise.
func pinsIn(ctx context.Context, name, contents string) ([]marker.Pin, error) {
	marked, err := khrespins.Marked(ctx, tree.Files{name: contents})
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(marked, func(p marker.Pin) bool {
		_, ok := Pinned(&p)

		return !ok
	}), nil
}
