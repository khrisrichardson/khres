// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// securityDatabase is Wolfi's security database: for each package, the
// version that fixes each advisory.
const securityDatabase = "https://packages.wolfi.dev/os/security.json"

// securityLimit bounds Wolfi's security database, 4 MB in December 2026.
const securityLimit = 64 << 20

// advisoriesName keys Wolfi's section of the advisories file.
const advisoriesName = "wolfi"

// AdvisoryFiles are the files that pin Wolfi packages: each env.yaml.
var AdvisoryFiles = []string{"**/" + khrespins.EnvFile}

// AdvisoryFloors are what Wolfi's source raises of AdvisoryFiles: the values
// of their source setters, as a floor, which the pins' owner chooses.
var AdvisoryFloors = []declaration.Output{
	{Kind: declaration.Shared, Floor: true, Paths: AdvisoryFiles, Part: khrespins.SourceSetters()},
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

// pinnedVersions returns the Wolfi packages the env.yaml files of source pin,
// by name, each with the versions they pin, sorted.
func pinnedVersions(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	envs, err := source.Glob(ctx, "**/"+khrespins.EnvFile)
	if err != nil {
		return nil, err
	}

	pinned := map[string][]string{}

	for _, file := range envs {
		env, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		for _, p := range pinsIn(env) {
			if !slices.Contains(pinned[p.name], p.version) {
				pinned[p.name] = append(pinned[p.name], p.version)
				slices.Sort(pinned[p.name])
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, securityDatabase, http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", securityDatabase, err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("read %s: %s", securityDatabase, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, securityLimit))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", securityDatabase, err)
	}

	packages, err := securityFixes(body, pinned)
	if err != nil {
		return nil, err
	}

	return json.Marshal(fixes{Modified: resp.Header.Get("Last-Modified"), Packages: packages})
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

// raisePins returns env, an env.yaml, with each Wolfi pin whose package the
// section's fixes list moved to the highest fix above it, as Floor decides.
func raisePins(section json.RawMessage, _, env string) (string, error) {
	var f fixes
	if err := json.Unmarshal(section, &f); err != nil {
		return "", fmt.Errorf("parse Wolfi's advisories: %w", err)
	}

	return raised(env, f.Packages)
}

// raised returns env, an env.yaml, with each Wolfi pin whose package fixes
// lists, by package and version, moved to the highest of those versions
// above it, as Floor decides. A pin at or above every fix stays.
func raised(env string, fixes map[string]map[string][]string) (string, error) {
	var b strings.Builder

	for line := range strings.Lines(env) {
		for _, p := range pinsIn(line) {
			versions := fixes[p.name]
			if len(versions) == 0 {
				continue
			}

			to, err := Floor(p.version, slices.Sorted(maps.Keys(versions)))
			if err != nil {
				return "", fmt.Errorf("%s: %w", p.name, err)
			}

			if to != p.version {
				value := strings.Replace(p.value, p.version, to, 1)
				line = strings.Replace(line, p.key+": "+p.value, p.key+": "+value, 1)
			}
		}

		b.WriteString(line)
	}

	return b.String(), nil
}

// pin is a Wolfi package an env.yaml pins, on a line of it.
type pin struct {
	name, version, key, value string
}

// pinsIn returns the Wolfi packages env pins, in the order of its lines.
func pinsIn(env string) []pin {
	var out []pin

	for line := range strings.Lines(env) {
		pins, ok := khrespins.Parse(line)
		if !ok {
			continue
		}

		for i := range pins {
			if !IsSetter(pins[i].Setter) {
				continue
			}

			name, err := Package(pins[i].Setter)
			if err != nil {
				continue
			}

			out = append(out, pin{
				name: name, version: pins[i].Pinned(), key: pins[i].Key, value: pins[i].Value,
			})
		}
	}

	return out
}
