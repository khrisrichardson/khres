// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package osv finds the known vulnerabilities of package versions in osv.dev,
// the database osv-scanner reads, and so the one OpenSSF Scorecard counts, and
// the smallest version of each package that fixes them. It reads a range of
// versions as semantic versions, which is how osv.dev orders those of Go
// modules and npm packages. It imports nothing of Dagger.
package osv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

// Ecosystems osv.dev names packages in.
const (
	// Go is the ecosystem of Go modules, named by module path.
	Go = "Go"
	// Npm is the ecosystem of npm packages.
	Npm = "npm"
)

// API is osv.dev's API, which Fixes queries.
const API = "https://api.osv.dev/v1"

// batchSize is the most queries one querybatch request takes.
const batchSize = 1000

// limit bounds a response body, which a vulnerability's record stays well
// under, so a runaway response fails rather than filling memory.
const limit = 16 << 20

// Package is a version of a package: its ecosystem, its name in that
// ecosystem, such as golang.org/x/net, and its version, with or without a
// leading v, such as v0.61.0.
type Package struct {
	Ecosystem string
	Name      string
	Version   string
}

// Fixes returns, for each of pkgs that a known vulnerability affects, the
// smallest version above its own that none of the vulnerabilities affecting it
// affects, as osv.dev writes it, without a leading v. A package left out has no
// known vulnerability, or one that no version fixes, which no move clears. It
// sends one querybatch request per 1,000 packages, then reads each
// vulnerability found once, with client.
func Fixes(ctx context.Context, client *http.Client, pkgs []Package) (map[Package]string, error) {
	if client == nil {
		return nil, errors.New("osv: no HTTP client")
	}
	ids, err := query(ctx, client, pkgs)
	if err != nil {
		return nil, err
	}
	vulns := map[string]*Vulnerability{}
	fixes := map[Package]string{}
	for i, p := range pkgs {
		var affecting []*Vulnerability
		for _, id := range ids[i] {
			v, ok := vulns[id]
			if !ok {
				if v, err = vulnerability(ctx, client, id); err != nil {
					return nil, err
				}
				vulns[id] = v
			}
			affecting = append(affecting, v)
		}
		if fix, ok := Fix(p, affecting); ok {
			fixes[p] = fix
		}
	}
	return fixes, nil
}

// Fix returns the smallest version of p above its own that none of vulns
// affects, from the versions their ranges fix p at, and false when no fix
// clears every one of vulns that affects p's version.
func Fix(p Package, vulns []*Vulnerability) (string, bool) {
	var candidates []string
	affected := false
	for _, v := range vulns {
		for _, a := range v.Affected {
			if !a.names(p) {
				continue
			}
			for _, r := range a.Ranges {
				affected = affected || r.affects(p.Version)
				for _, e := range r.Events {
					if e.Fixed != "" && semver.Compare(canonical(e.Fixed), canonical(p.Version)) > 0 {
						candidates = append(candidates, e.Fixed)
					}
				}
			}
		}
	}
	if !affected {
		return "", false
	}
	slices.SortFunc(candidates, func(a, b string) int {
		return semver.Compare(canonical(a), canonical(b))
	})
	for _, c := range candidates {
		if !anyAffects(p, c, vulns) {
			return c, true
		}
	}
	return "", false
}

// anyAffects reports whether any of vulns affects version of p.
func anyAffects(p Package, version string, vulns []*Vulnerability) bool {
	for _, v := range vulns {
		for _, a := range v.Affected {
			if !a.names(p) {
				continue
			}
			for _, r := range a.Ranges {
				if r.affects(version) {
					return true
				}
			}
		}
	}
	return false
}

// Vulnerability is the part of an osv.dev record Fix reads: what it affects.
type Vulnerability struct {
	ID       string     `json:"id"`
	Affected []Affected `json:"affected"`
}

// Affected is a package a vulnerability affects, and the ranges of its
// versions it affects.
type Affected struct {
	Package struct {
		Ecosystem string `json:"ecosystem"`
		Name      string `json:"name"`
	} `json:"package"`
	Ranges []Range `json:"ranges"`
}

// names reports whether a names p's package.
func (a *Affected) names(p Package) bool {
	return a.Package.Ecosystem == p.Ecosystem && a.Package.Name == p.Name
}

// Range is a range of affected versions, as the events that open and close
// it: introduced opens it, fixed closes it below that version, and
// last_affected closes it above.
type Range struct {
	Type   string  `json:"type"`
	Events []Event `json:"events"`
}

// Event is one bound of a Range; exactly one of its fields is set.
type Event struct {
	Introduced   string `json:"introduced,omitempty"`
	Fixed        string `json:"fixed,omitempty"`
	LastAffected string `json:"last_affected,omitempty"`
}

// affects reports whether r includes version: the last event at or below it, in
// version order, opened the range rather than closing it. A range osv.dev
// orders by git commit, not by version, affects no version here.
func (r *Range) affects(version string) bool {
	if r.Type != "SEMVER" && r.Type != "ECOSYSTEM" {
		return false
	}
	v := canonical(version)
	in := false
	events := slices.Clone(r.Events)
	slices.SortStableFunc(events, func(a, b Event) int {
		return semver.Compare(canonical(a.version()), canonical(b.version()))
	})
	for _, e := range events {
		switch {
		case e.Introduced != "":
			if e.Introduced == "0" || semver.Compare(v, canonical(e.Introduced)) >= 0 {
				in = true
			}
		case e.Fixed != "":
			if semver.Compare(v, canonical(e.Fixed)) >= 0 {
				in = false
			}
		case e.LastAffected != "":
			if semver.Compare(v, canonical(e.LastAffected)) > 0 {
				in = false
			}
		}
	}
	return in
}

// version returns the version e is at, "0" for the start of all versions.
func (e Event) version() string {
	return e.Introduced + e.Fixed + e.LastAffected
}

// canonical returns version as a semantic version with its leading v, which
// x/mod/semver compares, and "0" as v0.0.0, the lowest of all.
func canonical(version string) string {
	if version == "0" {
		return "v0.0.0"
	}
	return "v" + strings.TrimPrefix(version, "v")
}

// query returns, for each of pkgs in order, the IDs of the vulnerabilities
// osv.dev knows affect it.
func query(ctx context.Context, client *http.Client, pkgs []Package) ([][]string, error) {
	type q struct {
		Package struct {
			Ecosystem string `json:"ecosystem"`
			Name      string `json:"name"`
		} `json:"package"`
		Version string `json:"version"`
	}
	ids := make([][]string, 0, len(pkgs))
	for batch := range slices.Chunk(pkgs, batchSize) {
		queries := make([]q, len(batch))
		for i, p := range batch {
			queries[i].Package.Ecosystem = p.Ecosystem
			queries[i].Package.Name = p.Name
			queries[i].Version = strings.TrimPrefix(p.Version, "v")
		}
		body, err := json.Marshal(map[string]any{"queries": queries})
		if err != nil {
			return nil, err
		}
		var answer struct {
			Results []struct {
				Vulns []struct {
					ID string `json:"id"`
				} `json:"vulns"`
				NextPageToken string `json:"next_page_token"`
			} `json:"results"`
		}
		if err := send(ctx, client, http.MethodPost, API+"/querybatch", body, &answer); err != nil {
			return nil, err
		}
		if len(answer.Results) != len(batch) {
			return nil, fmt.Errorf("osv: %d answers to %d queries", len(answer.Results), len(batch))
		}
		for i, r := range answer.Results {
			// A package with more vulnerabilities than one page holds would
			// read as one with fewer.
			if r.NextPageToken != "" {
				return nil, fmt.Errorf("osv: %s %s has more vulnerabilities than one page",
					batch[i].Name, batch[i].Version)
			}
			found := make([]string, len(r.Vulns))
			for j, v := range r.Vulns {
				found[j] = v.ID
			}
			ids = append(ids, found)
		}
	}
	return ids, nil
}

// vulnerability returns osv.dev's record of the vulnerability id.
func vulnerability(ctx context.Context, client *http.Client, id string) (*Vulnerability, error) {
	var v Vulnerability
	address := API + "/vulns/" + url.PathEscape(id)
	if err := send(ctx, client, http.MethodGet, address, nil, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// send sends a request to address with client, and decodes the answer, which
// must be 200, into out.
func send(
	ctx context.Context, client *http.Client, method, address string, body []byte, out any,
) error {
	var reader io.Reader = http.NoBody
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("osv: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return fmt.Errorf("osv: read %s: %w", address, err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("osv: %s: %s", address, resp.Status)
	}
	if len(data) > limit {
		return fmt.Errorf("osv: %s: the response is larger than %d bytes", address, limit)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("osv: %s: %w", address, err)
	}
	return nil
}
