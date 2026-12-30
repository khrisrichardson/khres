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

// AdvisoryFiles are the files that may pin Wolfi packages: every one with a marked pin.
var AdvisoryFiles = []string{khrespins.MarkedFiles}

// AdvisoryFloors are what Wolfi's source raises of AdvisoryFiles: the values of the pins
// of YAML and Go files, as a floor, which the pins' owner chooses. It raises none of a
// TOML file, whose pins no part names.
var AdvisoryFloors = []declaration.Output{
	{
		Kind: declaration.Shared, Floor: true, Paths: declaration.YAMLFiles,
		Part: khrespins.SourceSetters(),
	},
	{
		Kind: declaration.Shared, Floor: true, Paths: []string{"**/*.go"},
		Part: khrespins.GoPins(),
	},
}

//nolint:gochecknoinits // an owner registers its source in init, as a database/sql driver does
func init() {
	advisories.Register(&advisories.Source{
		Name:        advisoriesName,
		Files:       AdvisoryFiles,
		Find:        pinningFiles,
		Outputs:     AdvisoryFloors,
		Marks:       isWolfi,
		Pinned:      pinnedVersions,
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

// pinningFiles returns the files of source that pin a Wolfi package, among those that
// AdvisoryFloors names.
func pinningFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	marked, err := khrespins.Markers(ctx, source)
	if err != nil {
		return nil, err
	}

	var raised, files []string

	for i := range AdvisoryFloors {
		raised = append(raised, AdvisoryFloors[i].Paths...)
	}

	for i := range marked {
		if _, ok := Pinned(&marked[i]); ok && !slices.Contains(files, marked[i].File) {
			files = append(files, marked[i].File)
		}
	}

	if len(files) == 0 {
		return nil, nil
	}

	return tree.Select(files, raised, nil)
}

// pinnedVersions returns the Wolfi packages that pinningFiles of source pin, by name, each
// with the versions they pin, sorted.
func pinnedVersions(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := pinningFiles(ctx, source)
	if err != nil {
		return nil, err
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

// isWolfi reports whether purl, as a marker has it, names a Wolfi package.
func isWolfi(purl string) bool {
	_, ok := Pinned(&marker.Pin{Purl: purl})

	return ok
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
	pins, err := pinsIn(ctx, file.Name, file.Contents)
	if err != nil {
		return "", nil, err
	}

	var (
		moved []marker.Pin
		held  []advisories.Held
	)

	for i := range pins {
		of, _ := Pinned(&pins[i])

		versions := fixes[of]
		if len(versions) == 0 {
			continue
		}

		to, kept, floorErr := floorWithin(&pins[i], versions, keeps)
		if floorErr != nil {
			return "", nil, fmt.Errorf("%s: %w", of, floorErr)
		}

		if kept != nil {
			held = append(held, *kept)
		}

		if to != pins[i].Version {
			pins[i].Version = to
			moved = append(moved, pins[i])
		}
	}

	if len(moved) == 0 {
		return file.Contents, held, nil
	}

	written, err := marker.Write(file.Name, file.Contents, moved)

	return written, held, err
}

// floorWithin returns the version pin moves to: the highest of fixes, the advisories each
// version of its package fixes, that keeps lets it go to, or its own when none is above
// it. It returns the highest fix too when that is another, as held.
func floorWithin(
	pin *marker.Pin, fixes map[string][]string, keeps advisories.Keeps,
) (string, *advisories.Held, error) {
	versions := slices.Sorted(maps.Keys(fixes))

	fix, err := Floor(pin.Version, versions)
	if err != nil || fix == pin.Version || keeps == nil {
		return fix, nil, err
	}

	of, _ := Pinned(pin)
	at := advisories.Pin{
		File: pin.File, Line: pin.Line, Name: of, Purl: pin.Written, Version: pin.Version,
	}

	why := keeps(&at, fix)
	if why == "" {
		return fix, nil, nil
	}

	to, err := Floor(pin.Version, slices.DeleteFunc(slices.Clone(versions), func(v string) bool {
		return keeps(&at, v) != ""
	}))
	if err != nil {
		return "", nil, err
	}

	var left []string

	for _, version := range versions {
		order, err := CompareVersions(version, to)
		if err != nil {
			return "", nil, err
		}

		if order > 0 {
			left = append(left, fixes[version]...)
		}
	}

	slices.Sort(left)

	return to, &advisories.Held{
		Pin: at, Fix: fix, Vulnerabilities: slices.Compact(left),
		Kept: at, Version: fix, Why: why,
	}, nil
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
