// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package osv finds the known vulnerabilities of package versions in osv.dev,
// the database osv-scanner reads, and so the one OpenSSF Scorecard counts, and
// the smallest version of each package that fixes them. Known finds them in
// any ecosystem osv.dev knows, since osv.dev itself decides which versions a
// vulnerability affects, and FixedAt adds the versions each record says fix
// it, for the caller to order. Fixes orders versions here, as semantic
// versions, which is how osv.dev orders those of Go modules, npm packages and
// crates, so it takes only those.
//
// It asks osv.dev in one batch query per 1,000 packages and reads each
// vulnerability found once, with the HTTP client its caller gives it. OfPackage instead
// reads all that is known of one package in a request for each page. A query
// is a POST, which it marks as safe to repeat as net/http documents, so a client that
// retries can send it again.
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
	"sync"

	"golang.org/x/mod/semver"
)

// Ecosystems osv.dev names packages in.
const (
	// Go is the ecosystem of Go modules, named by module path.
	Go = "Go"
	// Npm is the ecosystem of npm packages.
	Npm = "npm"
	// CratesIO is the ecosystem of Rust crates, named as crates.io names them.
	CratesIO = "crates.io"
	// Wolfi is the ecosystem of Wolfi's packages, named as its os repository
	// names them, at versions such as 1.2.3-r4.
	Wolfi = "Wolfi"
	// GitHubActions is the ecosystem of GitHub Actions, named owner/repo.
	GitHubActions = "GitHub Actions"
)

// Alpine returns the ecosystem of the Alpine Linux release branch, such as
// Alpine:v3.23 for v3.23, whose packages are named as its aports name them.
func Alpine(branch string) string {
	return "Alpine:" + branch
}

// semantic are the ecosystems whose versions osv.dev orders as semantic
// versions, as Fix orders them.
var semantic = []string{Go, Npm, CratesIO}

// API is osv.dev's API, which Known and Fixes query.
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

// Known returns, for each of pkgs that a known vulnerability affects, the IDs
// of the vulnerabilities affecting it, as osv.dev decides by the version order
// of the package's ecosystem, in any ecosystem it knows. A package left out has
// no known vulnerability. It sends one querybatch request per 1,000 packages,
// with client, and reads no vulnerability's record.
func Known(ctx context.Context, client *http.Client, pkgs []Package) (map[Package][]string, error) {
	if client == nil {
		return nil, errors.New("osv: no HTTP client")
	}

	ids, err := query(ctx, client, pkgs)
	if err != nil {
		return nil, err
	}

	known := map[Package][]string{}

	for i, p := range pkgs {
		if len(ids[i]) > 0 {
			known[p] = slices.Compact(slices.Sorted(slices.Values(append(known[p], ids[i]...))))
		}
	}

	return known, nil
}

// Versions returns, for each of versions of the package name in ecosystem that a
// known vulnerability affects, the IDs of the vulnerabilities affecting it, by
// version, as Known finds them. A version left out has no known vulnerability.
func Versions(
	ctx context.Context, client *http.Client, ecosystem, name string, versions []string,
) (map[string][]string, error) {
	pkgs := make([]Package, len(versions))
	for i, v := range versions {
		pkgs[i] = Package{Ecosystem: ecosystem, Name: name, Version: v}
	}

	known, err := Known(ctx, client, pkgs)
	if err != nil {
		return nil, err
	}

	byVersion := make(map[string][]string, len(known))
	for p, ids := range known {
		byVersion[p.Version] = ids
	}

	return byVersion, nil
}

// Fixes returns, for each of pkgs that a known vulnerability affects, the
// smallest version above its own that none of the vulnerabilities affecting it
// affects, as osv.dev writes it, without a leading v. A package left out has no
// known vulnerability, or one that no version fixes, which no move clears. It
// sends one querybatch request per 1,000 packages, then reads each
// vulnerability found once, with client. A package of an ecosystem whose
// versions are not semantic versions, such as Wolfi's, fails: its fix would be
// chosen in the wrong order.
func Fixes(ctx context.Context, client *http.Client, pkgs []Package) (map[Package]string, error) {
	if client == nil {
		return nil, errors.New("osv: no HTTP client")
	}

	for _, p := range pkgs {
		if !slices.Contains(semantic, p.Ecosystem) {
			return nil, fmt.Errorf("osv: %s %s: Fixes orders only the versions of %s; Known finds "+
				"the vulnerabilities of %s", p.Ecosystem, p.Name, strings.Join(semantic, ", "), p.Ecosystem)
		}
	}

	affecting, err := records(ctx, client, pkgs)
	if err != nil {
		return nil, err
	}

	fixes := map[Package]string{}

	for p, vulns := range affecting {
		if fix, ok := Fix(p, vulns); ok {
			fixes[p] = fix
		}
	}

	return fixes, nil
}

// FixedAt returns, for each of pkgs that a known vulnerability affects, the
// ID of each vulnerability affecting it, with the versions its record says
// fix the package, as osv.dev writes them, in any ecosystem osv.dev knows. An
// ID with no versions has no fix yet. The versions are sorted as strings, not
// as versions: osv.dev orders them by the package's ecosystem, as the caller
// must, since Fix orders only semantic versions. It sends one querybatch
// request per 1,000 packages, then reads each vulnerability found once, with
// client.
func FixedAt(ctx context.Context, client *http.Client, pkgs []Package) (
	map[Package]map[string][]string, error,
) {
	if client == nil {
		return nil, errors.New("osv: no HTTP client")
	}

	affecting, err := records(ctx, client, pkgs)
	if err != nil {
		return nil, err
	}

	fixed := map[Package]map[string][]string{}

	for p, vulns := range affecting {
		byID := map[string][]string{}
		for _, v := range vulns {
			byID[v.ID] = v.fixedAt(p)
		}

		fixed[p] = byID
	}

	return fixed, nil
}

// Fixed returns the ID of each of vulns that affects p's version, with the versions that its
// record says fix p: what FixedAt returns of p, of records that the caller has. It orders
// versions as Fix does, so it takes only a package of an ecosystem whose versions are
// semantic versions.
func Fixed(p Package, vulns []*Vulnerability) map[string][]string {
	fixed := map[string][]string{}

	for _, v := range vulns {
		if v.affects(p) {
			fixed[v.ID] = v.fixedAt(p)
		}
	}

	return fixed
}

// Vulnerabilities returns, for each of pkgs that a known vulnerability affects,
// osv.dev's records of the vulnerabilities affecting it. A package with no
// version names every vulnerability of the package, whichever versions it
// affects. It sends one querybatch request per 1,000 packages, then reads each
// vulnerability found once, with client.
func Vulnerabilities(ctx context.Context, client *http.Client, pkgs []Package) (
	map[Package][]*Vulnerability, error,
) {
	if client == nil {
		return nil, errors.New("osv: no HTTP client")
	}

	return records(ctx, client, pkgs)
}

// OfPackage returns every record osv.dev has of the package name in ecosystem, whichever
// versions each affects, in the order osv.dev gives them. It asks for whole records, a page
// at a time, with client, so a package with hundreds of them takes a request or a few, where
// Vulnerabilities reads each one by itself.
func OfPackage(ctx context.Context, client *http.Client, ecosystem, name string) (
	[]*Vulnerability, error,
) {
	if client == nil {
		return nil, errors.New("osv: no HTTP client")
	}

	type named struct {
		Ecosystem string `json:"ecosystem"`
		Name      string `json:"name"`
	}

	ask := struct {
		Package named  `json:"package"`
		Page    string `json:"page_token,omitempty"`
	}{Package: named{Ecosystem: ecosystem, Name: name}}

	var all []*Vulnerability

	for {
		body, err := json.Marshal(ask)
		if err != nil {
			return nil, fmt.Errorf("encode the query: %w", err)
		}

		var page struct {
			Vulns []*Vulnerability `json:"vulns"`
			Next  string           `json:"next_page_token"`
		}
		if err := send(ctx, client, http.MethodPost, API+"/query", body, &page); err != nil {
			return nil, err
		}

		all = append(all, page.Vulns...)

		if page.Next == "" {
			return all, nil
		}

		if page.Next == ask.Page {
			return nil, fmt.Errorf("osv: %s %s: a page names itself as the next", ecosystem, name)
		}

		ask.Page = page.Next
	}
}

// readers bounds how many records are read at once by records: enough that a few
// hundred take seconds, not minutes, and few enough to stay polite to osv.dev.
const readers = 8

// records returns, for each of pkgs that a known vulnerability affects, the
// records of the vulnerabilities affecting it, reading each one once, up to
// readers at a time. The first read that fails stops the rest.
func records(ctx context.Context, client *http.Client, pkgs []Package) (
	map[Package][]*Vulnerability, error,
) {
	ids, err := query(ctx, client, pkgs)
	if err != nil {
		return nil, err
	}

	var unique []string
	for _, found := range ids {
		unique = append(unique, found...)
	}

	unique = slices.Compact(slices.Sorted(slices.Values(unique)))

	vulns, err := read(ctx, client, unique)
	if err != nil {
		return nil, err
	}

	affecting := map[Package][]*Vulnerability{}
	for i, p := range pkgs {
		if len(ids[i]) == 0 || affecting[p] != nil {
			continue
		}

		for _, id := range ids[i] {
			affecting[p] = append(affecting[p], vulns[id])
		}
	}

	return affecting, nil
}

// read returns osv.dev's record of each of ids, reading up to readers at once.
func read(ctx context.Context, client *http.Client, ids []string) (
	map[string]*Vulnerability, error,
) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	got := make([]*Vulnerability, len(ids))
	errs := make([]error, len(ids))
	next := make(chan int)

	var wg sync.WaitGroup
	for range min(readers, len(ids)) {
		wg.Go(func() {
			for i := range next {
				if got[i], errs[i] = vulnerability(ctx, client, ids[i]); errs[i] != nil {
					cancel()
				}
			}
		})
	}

feed:
	for i := range ids {
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}

	close(next)
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	// No read failed, so only the caller's context can have ended, leaving
	// some never read.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	vulns := make(map[string]*Vulnerability, len(ids))
	for i, id := range ids {
		vulns[id] = got[i]
	}

	return vulns, nil
}

// Fix returns the smallest version of p above its own that none of vulns
// affects, from the versions their ranges fix p at, and false when no fix
// clears every one of vulns that affects p's version.
func Fix(p Package, vulns []*Vulnerability) (string, bool) {
	if len(Affecting(p, vulns)) == 0 {
		return "", false
	}

	for _, fix := range fixesAbove(p, vulns) {
		if len(Affecting(p.at(fix), vulns)) == 0 {
			return fix, true
		}
	}

	return "", false
}

// FixWithin returns the version of p that the fewest of vulns affect, the smallest one of
// several, of p's own and of those above it that their ranges fix p at and allowed takes,
// or any when allowed is nil. It is for a package that may not move to what Fix returns, or
// that no version clears.
//
// Of the versions above, one that Naming finds a vulnerability of counts without it, and
// comes after any other with as few. So a caller can say what such a release would fix, and
// must have allowed refuse it, as Refusal does: the release may be malicious.
func FixWithin(p Package, vulns []*Vulnerability, allowed func(version string) bool) string {
	best, left, named := p.Version, len(Affecting(p, vulns)), false

	for _, fix := range fixesAbove(p, vulns) {
		if allowed != nil && !allowed(fix) {
			continue
		}

		names := len(Naming(p.at(fix), vulns))

		n := len(Affecting(p.at(fix), vulns)) - names
		if n < left || n == left && named && names == 0 {
			best, left, named = fix, n, names > 0
		}
	}

	return best
}

// Refusal returns why nothing may move to p's version, which vulnerabilities of vulns name
// alone, as the record of a malicious release does, or "" when none does.
func Refusal(p Package, vulns []*Vulnerability) string {
	named := Naming(p, vulns)

	switch len(named) {
	case 0:
		return ""
	case 1:
		return named[0] + " names that version: pin another"
	default:
		return strings.Join(named, ", ") + " name that version: pin another"
	}
}

// Trade is a version that fixes some of the vulnerabilities of a package's version, and has
// others itself.
type Trade struct {
	Version string
	// Fixes are the IDs of those that Version is free of, and Has of those that affect it.
	Fixes, Has []string
}

// Trades returns the versions above p's own that fix a vulnerability of it and have another,
// but for one that Naming finds a vulnerability of. Each vulnerability is among the Fixes of
// the smallest one alone.
func Trades(p Package, vulns []*Vulnerability) []Trade {
	var trades []Trade

	left := Affecting(p, vulns)

	for _, fix := range fixesAbove(p, vulns) {
		has := Affecting(p.at(fix), vulns)
		if len(has) == 0 || len(Naming(p.at(fix), vulns)) > 0 {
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

// Affecting returns the IDs of those of vulns that affect p's version, in order.
func Affecting(p Package, vulns []*Vulnerability) []string {
	var ids []string

	for _, v := range vulns {
		if v.affects(p) {
			ids = append(ids, v.ID)
		}
	}

	return ids
}

// Naming returns the IDs of those of vulns that affect p's version by its name alone, in
// order: no range includes it, so another version of p is free of them. A record of a
// malicious release is one.
func Naming(p Package, vulns []*Vulnerability) []string {
	var ids []string

	for _, v := range vulns {
		if v.affects(p) && !slices.ContainsFunc(v.Affected, func(a Affected) bool {
			return a.names(p) && a.ranges(p.Version)
		}) {
			ids = append(ids, v.ID)
		}
	}

	return ids
}

// fixesAbove returns the versions above p's own that a range of vulns fixes p at,
// smallest first.
func fixesAbove(p Package, vulns []*Vulnerability) []string {
	var fixes []string

	for _, v := range vulns {
		for _, fix := range v.fixes(p, Event.release) {
			if semver.Compare(canonical(fix), canonical(p.Version)) > 0 {
				fixes = append(fixes, fix)
			}
		}
	}

	slices.SortFunc(fixes, func(a, b string) int {
		return semver.Compare(canonical(a), canonical(b))
	})

	return fixes
}

// at returns p at version.
func (p Package) at(version string) Package {
	p.Version = version

	return p
}

// Vulnerability is the part of an osv.dev record Fix reads, what it affects,
// when osv.dev last modified it, and the IDs other databases give the same
// vulnerability. Upstream are those of the vulnerabilities that a distribution's record,
// such as one of Wolfi's, is about.
type Vulnerability struct {
	ID       string `json:"id"`
	Modified string `json:"modified,omitempty"`
	// Withdrawn is when osv.dev withdrew the record, or "" while it stands.
	Withdrawn string     `json:"withdrawn,omitempty"`
	Aliases   []string   `json:"aliases,omitempty"`
	Upstream  []string   `json:"upstream,omitempty"`
	Affected  []Affected `json:"affected"`
}

// affects reports whether v names p's version, or a range of v includes it.
func (v *Vulnerability) affects(p Package) bool {
	return slices.ContainsFunc(v.Affected, func(a Affected) bool {
		return a.names(p) &&
			(a.ranges(p.Version) || slices.ContainsFunc(a.Versions, func(version string) bool {
				return canonical(version) == canonical(p.Version)
			}))
	})
}

// fixedAt returns the versions v's ranges say fix p's package, sorted as
// strings, once each: released or not.
func (v *Vulnerability) fixedAt(p Package) []string { return v.fixes(p, Event.fix) }

// fixes returns what of returns of each event of v's ranges of versions of p's package, but
// for "", sorted as strings, once each. A commit is no version to move to.
func (v *Vulnerability) fixes(p Package, of func(Event) string) []string {
	var versions []string

	for _, a := range v.Affected {
		if !a.names(p) {
			continue
		}

		for _, r := range a.Ranges {
			if !r.versions() {
				continue
			}

			for _, e := range r.Events {
				if version := of(e); version != "" {
					versions = append(versions, version)
				}
			}
		}
	}

	return slices.Compact(slices.Sorted(slices.Values(versions)))
}

// Affected is a package a vulnerability affects, and the versions of it that it
// affects: those that Ranges include, and each of Versions.
type Affected struct {
	Package struct {
		Ecosystem string `json:"ecosystem"`
		Name      string `json:"name"`
	} `json:"package"`
	Ranges   []Range  `json:"ranges"`
	Versions []string `json:"versions,omitempty"`
}

// Unranged returns those of a's Versions that none of its Ranges includes.
func (a *Affected) Unranged() []string {
	return slices.DeleteFunc(slices.Clone(a.Versions), a.ranges)
}

// ranges reports whether one of a's Ranges includes version.
func (a *Affected) ranges(version string) bool {
	return slices.ContainsFunc(a.Ranges, func(r Range) bool { return r.affects(version) })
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

// Event is one bound of a Range; exactly one of its fields is set, but for Ends.
type Event struct {
	Introduced   string `json:"introduced,omitempty"`
	Fixed        string `json:"fixed,omitempty"`
	LastAffected string `json:"last_affected,omitempty"`
	// Ends is the version that fixes, where the range ends, when it is no release to move
	// to. Fixed is then the release to move to instead, or empty for none. No record of
	// osv.dev has it: FixedBy sets it.
	Ends string `json:"ends,omitempty"`
}

// FixedBy returns e, a fix, with release as the one to move to, or none when that is empty.
// The range ends where it did.
func (e Event) FixedBy(release string) Event {
	if release == e.Fixed {
		return e
	}

	return Event{Fixed: release, Ends: e.Fixed}
}

// affects reports whether r includes version: the last event at or below it, in
// version order, opened the range rather than closing it. A range osv.dev
// orders by git commit, not by version, affects no version here.
func (r *Range) affects(version string) bool {
	if !r.versions() {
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
		case e.Ends != "" || e.Fixed != "":
			if semver.Compare(v, canonical(e.version())) >= 0 {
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

// versions reports whether r is a range of versions, not of commits.
func (r *Range) versions() bool { return r.Type == "SEMVER" || r.Type == "ECOSYSTEM" }

// release returns the version to move to for e, or "" for none.
func (e Event) release() string { return e.Fixed }

// fix returns the version that e says fixes, or "" for none.
func (e Event) fix() string {
	if e.Ends != "" {
		return e.Ends
	}

	return e.Fixed
}

// version returns the version e is at, "0" for the start of all versions.
func (e Event) version() string {
	return e.Introduced + e.fix() + e.LastAffected
}

// canonical returns version as a semantic version with its leading v, which
// x/mod/semver compares, and "0" as v0.0.0-0, the lowest of all: a pseudo-version of a
// module with no release, as v0.0.0-20190125091013-d26f9f9a57f3, is below v0.0.0.
func canonical(version string) string {
	if version == "0" {
		return "v0.0.0-0"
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
		Version string `json:"version,omitempty"`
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
			return nil, fmt.Errorf("encode the queries: %w", err)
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
		return fmt.Errorf("prepare the request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		// The query is a POST only for its size, and changes nothing. This tells an
		// http.Transport, and a client that retries, that it is safe to send again;
		// with no value, it is not sent.
		req.Header["Idempotency-Key"] = nil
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

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("osv: %s: %w", address, ErrUnknown)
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
