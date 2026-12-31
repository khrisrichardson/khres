// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

const (
	// securityPath and indexPath are where Wolfi's security database is, and its index of
	// one architecture, and queryPath where osv.dev is asked about a package.
	securityPath = "/os/security.json"
	indexPath    = "/os/x86_64/APKINDEX.tar.gz"
	otherIndex   = "/os/aarch64/APKINDEX.tar.gz"
	queryPath    = "/v1/query"
	// modified is when the test's security database was modified.
	modified = "Wed, 30 Dec 2026 00:00:00 GMT"
	// lonePackage has records at osv.dev and none in the security database, which knows
	// the package it is built from.
	lonePackage = "libstdc++"
	// loneCVE is an advisory that the security database alone lists.
	loneCVE = "CVE-2024-52005"
	// gitFix is the version that fixes it.
	gitFix = "2.49.0-r0"
)

// databases is an http.RoundTripper that answers for Wolfi and osv.dev.
type databases struct {
	// security is the security database's fixes, by package.
	security map[string]map[string][]string
	// records are osv.dev's of each package.
	records map[string][]string
	// index is the versions of each package that Wolfi's index has, and lacks the ones
	// that its index of the other architecture does not.
	index, lacks map[string][]string
	// bodies replace the answer at a path, and failing are the paths that answer 500.
	bodies  map[string]string
	failing string
	// asked are the paths asked for, in order.
	asked []string
}

// record returns osv.dev's record id of the Wolfi package name, about upstream, with a fix at
// each of fixed.
func record(id, name, upstream string, fixed ...string) string {
	affected := make([]string, 0, len(fixed)+1)

	for _, f := range append(fixed, "") {
		events := `{"introduced":"0"}`
		if f != "" {
			events += `,{"fixed":"` + f + `"}`
		}

		affected = append(affected, `{"package":{"ecosystem":"Wolfi","name":"`+name+
			`"},"ranges":[{"type":"ECOSYSTEM","events":[`+events+`]}]}`)
	}

	return `{"id":"` + id + `","upstream":["` + upstream + `"],"affected":[
		{"package":{"ecosystem":"Chainguard","name":"` + name + `"},
		 "ranges":[{"type":"ECOSYSTEM","events":[{"fixed":"99-r0"}]}]},` +
		strings.Join(affected, ",") + `]}`
}

// apkindex returns an index, as Wolfi packs one, that has versions of each package.
func apkindex(versions, lacks map[string][]string) string {
	var text strings.Builder

	for name, all := range versions {
		for _, v := range all {
			if !slices.Contains(lacks[name], v) {
				fmt.Fprintf(&text, "C:Q1x=\nP:%s\nV:%s\nA:x86_64\n\n", name, v)
			}
		}
	}

	var packed bytes.Buffer

	zipped := gzip.NewWriter(&packed)
	files := tar.NewWriter(zipped)

	for name, contents := range map[string]string{"DESCRIPTION": "x", "APKINDEX": text.String()} {
		_ = files.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(contents))})
		_, _ = io.WriteString(files, contents)
	}

	_ = files.Close()
	_ = zipped.Close()

	return packed.String()
}

func (d *databases) RoundTrip(r *http.Request) (*http.Response, error) {
	d.asked = append(d.asked, r.URL.Path)
	w := httptest.NewRecorder()

	if r.URL.Path == securityPath {
		w.Header().Set("Last-Modified", modified)
	}

	switch body, ok := d.bodies[r.URL.Path]; {
	case r.URL.Path == d.failing:
		w.WriteHeader(http.StatusInternalServerError)
	case ok:
		_, _ = w.WriteString(body)
	case r.URL.Path == securityPath:
		_, _ = w.WriteString(d.database())
	case r.URL.Path == queryPath:
		answer, err := d.answer(r.Body)
		if err != nil {
			return nil, err
		}

		_, _ = w.WriteString(answer)
	case r.URL.Path == indexPath:
		_, _ = w.WriteString(apkindex(d.index, nil))
	case r.URL.Path == otherIndex:
		_, _ = w.WriteString(apkindex(d.index, d.lacks))
	default:
		w.WriteHeader(http.StatusNotFound)
	}

	return w.Result(), nil
}

// database returns the security database.
func (d *databases) database() string {
	packages := make([]string, 0, len(d.security)+1)
	packages = append(packages, `{"pkg":{"name":"another","secfixes":{}}}`)

	for name, fixes := range d.security {
		versions := make([]string, 0, len(fixes))
		for version, ids := range fixes {
			versions = append(versions, `"`+version+`":["`+strings.Join(ids, `","`)+`"]`)
		}

		packages = append(packages,
			`{"pkg":{"name":"`+name+`","secfixes":{`+strings.Join(versions, ",")+`}}}`)
	}

	return `{"packages":[` + strings.Join(packages, ",") + `]}`
}

// answer returns osv.dev's answer to query, which is about one package.
func (d *databases) answer(query io.Reader) (string, error) {
	var asked struct {
		Package struct {
			Ecosystem string `json:"ecosystem"`
			Name      string `json:"name"`
		} `json:"package"`
	}
	if err := json.NewDecoder(query).Decode(&asked); err != nil {
		return "", fmt.Errorf("parsing the query: %w", err)
	}

	if asked.Package.Ecosystem != "Wolfi" {
		return "{}", nil
	}

	return `{"vulns":[` + strings.Join(d.records[asked.Package.Name], ",") + `]}`, nil
}

// fetched returns the fixes that d has of name, pinned at version.
func fetched(t *testing.T, d *databases, name, version string) *Fixes {
	t.Helper()

	fixes, err := FetchFixes(t.Context(), &http.Client{Transport: d},
		map[string][]string{name: {version}})
	if err != nil {
		t.Fatal(err)
	}

	return fixes
}

// Every fix that either database lists is kept, once, under the name that the security
// database has for it, and what never affected a package cancels no fix.
func TestFetchFixes(t *testing.T) {
	const early, late = "0.20.1-r2", "0.21.0-r0"

	for name, c := range map[string]struct {
		pkg, pin string
		security map[string][]string
		records  []string
		want     map[string][]string
	}{
		"the security database alone": {
			pkg: gitPackage, security: map[string][]string{gitFix: {loneCVE}},
			records: []string{record(firstAdvisory, gitPackage, "CVE-1", "2.54.0-r0")}, pin: "2.54.0-r0",
			want: map[string][]string{gitFix: {loneCVE}, "2.54.0-r0": {firstAdvisory}},
		},
		"osv.dev alone": {
			pkg:     lonePackage,
			records: []string{record(firstAdvisory, lonePackage, "CVE-2023-4039", "13.2.0-r3")},
			want:    map[string][]string{"13.2.0-r3": {firstAdvisory}},
		},
		"both, at one version": {
			pkg: gitPackage, security: map[string][]string{gitFix: {"GHSA-1", loneCVE, loneCVE}},
			records: []string{
				record(firstAdvisory, gitPackage, loneCVE, gitFix, gitFix),
				record("GHSA-1", gitPackage, "CVE-9", gitFix),
				record(secondAdvisory, gitPackage, "CVE-2", gitFix),
				record(secondAdvisory, gitPackage, "CVE-2", gitFix),
			},
			want: map[string][]string{gitFix: {secondAdvisory, loneCVE, "GHSA-1"}},
		},
		"two records of one advisory": {
			pkg: "controller-gen", security: map[string][]string{late: {loneCVE}},
			records: []string{
				record(firstAdvisory, "controller-gen", loneCVE, early),
				record(secondAdvisory, "controller-gen", loneCVE, late),
			},
			want: map[string][]string{early: {firstAdvisory}, late: {loneCVE}},
		},
		"never affected, says the security database": {
			pkg: gitPackage, security: map[string][]string{neverAffected: {loneCVE}},
			records: []string{record(firstAdvisory, gitPackage, loneCVE, gitFix)},
			want:    map[string][]string{gitFix: {firstAdvisory}},
		},
		"never affected, says osv.dev": {
			pkg: gitPackage, security: map[string][]string{gitFix: {loneCVE}},
			records: []string{record(firstAdvisory, gitPackage, loneCVE, neverAffected)},
			want:    map[string][]string{gitFix: {loneCVE}},
		},
		"no version fixes it": {
			pkg: gitPackage, records: []string{record(firstAdvisory, gitPackage, loneCVE)},
		},
	} {
		if c.pin == "" {
			c.pin = "99-r0"
		}

		d := &databases{
			security: map[string]map[string][]string{"unpinned": {gitFix: {thirdAdvisory}}},
			records:  map[string][]string{c.pkg: c.records},
		}
		if c.security != nil {
			d.security[c.pkg] = c.security
		}

		got := fetched(t, d, c.pkg, c.pin)
		if !maps.EqualFunc(got.Packages[c.pkg], c.want, slices.Equal) ||
			len(got.Packages) > 1 || got.Modified != modified {
			t.Errorf("%s: FetchFixes = %+v; want %v", name, got, c.want)
		}

		if len(got.Unpublished) != 0 || !slices.Equal(d.asked, []string{securityPath, queryPath}) {
			t.Errorf("%s: asked for %q, %v unpublished; want no index read for a pin that has every fix",
				name, d.asked, got.Unpublished)
		}
	}
}

// With either database, or the index that a fix is looked up in, not to be read, there are
// no fixes, rather than those of the others.
func TestFetchFixesFails(t *testing.T) {
	const garbage = "<html>"

	for name, c := range map[string]struct {
		failing, says string
		bodies        map[string]string
	}{
		"security database down":    {failing: securityPath, says: "security.json"},
		"security database garbage": {bodies: map[string]string{securityPath: garbage}, says: "parse"},
		"security database empty":   {bodies: map[string]string{securityPath: "{}"}, says: "no package"},
		"osv.dev down":              {failing: queryPath, says: "the advisories of git"},
		"osv.dev garbage": {
			bodies: map[string]string{queryPath: garbage}, says: "the advisories of git",
		},
		"index down":    {failing: otherIndex, says: "aarch64"},
		"index garbage": {bodies: map[string]string{indexPath: garbage}, says: "unpack"},
		"index of no packages": {
			bodies: map[string]string{indexPath: apkindex(nil, nil)}, says: "the index has no package",
		},
	} {
		d := &databases{
			security: map[string]map[string][]string{gitPackage: {gitFix: {loneCVE}}},
			records:  map[string][]string{gitPackage: {record(firstAdvisory, gitPackage, "CVE-1", gitFix)}},
			index:    map[string][]string{gitPackage: {gitFix}},
			failing:  c.failing, bodies: c.bodies,
		}

		got, err := FetchFixes(t.Context(), &http.Client{Transport: d},
			map[string][]string{gitPackage: {"2.48.0-r0"}})
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: FetchFixes = %v, %v; want an error with %q", name, got, err, c.says)
		}
	}
}

// A fix above a pin that Wolfi's index lacks is the next version that the index has, for
// every architecture, and one with none holds the pin and names who lists it.
func TestUnpublishedFix(t *testing.T) {
	const next, later = "3.1.9-r0", "3.1.10-r0"

	listed := map[string]map[string][]string{cosignPackage: {fixVersion: {firstAdvisory}}}
	records := func(upstream string) map[string][]string {
		return map[string][]string{
			cosignPackage: {record(secondAdvisory, cosignPackage, upstream, fixVersion)},
		}
	}

	for name, c := range map[string]struct {
		security   map[string]map[string][]string
		records    map[string][]string
		has, lacks []string
		// to is where the pin goes, or source who lists the fix that keeps it where it is.
		to, source string
	}{
		"the index has it": {
			security: listed, has: []string{pinnedVersion, fixVersion, next}, to: fixVersion,
		},
		"a later one": {security: listed, has: []string{pinnedVersion, later, next}, to: next},
		"for one architecture": {
			security: listed, has: []string{next, later}, lacks: []string{next}, to: later,
		},
		"none, says the security database": {
			security: listed, has: []string{pinnedVersion}, source: fromSecurity,
		},
		"none, says osv.dev": {
			records: records("CVE-2"), has: []string{pinnedVersion}, source: fromOSV,
		},
		"none, both say": {
			security: listed, records: records(firstAdvisory), has: []string{"1-r0"}, source: fromBoth,
		},
		"no version of it": {security: listed, source: fromSecurity},
		"none but for one architecture": {
			security: listed, has: []string{next}, lacks: []string{next}, source: fromSecurity,
		},
	} {
		d := &databases{
			security: c.security, records: c.records,
			index: map[string][]string{cosignPackage: c.has, gitPackage: {"2-r0"}},
			lacks: map[string][]string{cosignPackage: c.lacks},
		}

		fixes := fetched(t, d, cosignPackage, pinnedVersion)
		if recorded := len(fixes.Unpublished) > 0; recorded != (c.to != fixVersion) {
			t.Errorf("%s: recorded as unpublished: %+v", name, fixes.Unpublished)
		}

		got, held := raisedBy(t, fixes)

		above, err := fixes.Above(cosignPackage, pinnedVersion)
		if err != nil || len(above.Advisories) != 1 {
			t.Errorf("%s: Above = %+v, %v; want one advisory", name, above, err)
		}

		if c.source == "" {
			want := strings.Replace(cosignGo, pinnedVersion, c.to, 1)
			if got != want || len(held) != 0 {
				t.Errorf("%s: raised = %q, held %+v; want it at %s", name, got, held, c.to)
			}

			if above.Version+above.Why != c.to {
				t.Errorf("%s: Above = %+v; want %s", name, above, c.to)
			}

			continue
		}

		if got != cosignGo || len(held) != 1 || held[0].Fix != fixVersion || held[0].Why != above.Why {
			t.Errorf("%s: raised = %q, held %+v; want it held for %q", name, got, held, above.Why)
		}

		if above.Version != fixVersion || !strings.Contains(above.Why, ": "+c.source+",") {
			t.Errorf("%s: Above = %+v; want %s, by %s", name, above, fixVersion, c.source)
		}
	}
}

// raisedBy returns what cosignGo is once raised by fixes, as a file of advisories has them,
// and what is held.
func raisedBy(t *testing.T, fixes *Fixes) (string, []advisories.Held) {
	t.Helper()

	section, err := json.Marshal(fixes)
	if err != nil {
		t.Fatal(err)
	}

	got, held, err := raisePins(t.Context(), section,
		&advisories.File{Name: inGo, Contents: cosignGo}, nil)
	if err != nil {
		t.Fatal(err)
	}

	return got, held
}

// Above names every advisory that a version above fixes, once, and none for a version that
// has them all.
func TestAbove(t *testing.T) {
	fixes := &Fixes{Packages: map[string]map[string][]string{cosignPackage: {
		"3.1.5-r0": {"CGA-0"}, "3.1.6-r8": {secondAdvisory}, fixVersion: {firstAdvisory, secondAdvisory},
	}}}

	above, err := fixes.Above(cosignPackage, pinnedVersion)
	if want := []string{firstAdvisory, secondAdvisory}; err != nil || above.Version != fixVersion ||
		!slices.Equal(above.Advisories, want) || above.Why != "" {
		t.Errorf("Above = %+v, %v; want %v, which %s fixes", above, err, want, fixVersion)
	}

	for _, name := range []string{cosignPackage, gitPackage} {
		if above, err := fixes.Above(name, fixVersion); err != nil || above.Version != "" ||
			len(above.Advisories) != 0 {
			t.Errorf("Above of %s = %+v, %v; want nothing", name, above, err)
		}
	}
}

// TestSecurityLimit checks that a security database one byte over
// securityLimit fails, naming the limit, and is never read cut short.
func TestSecurityLimit(t *testing.T) {
	d := &databases{bodies: map[string]string{securityPath: strings.Repeat(" ", securityLimit+1)}}
	limit := strconv.Itoa(securityLimit)

	_, err := FetchFixes(t.Context(), &http.Client{Transport: d}, nil)
	if err == nil || !strings.Contains(err.Error(), limit) {
		t.Errorf("FetchFixes of an oversized database = %v, want a failure naming %s", err, limit)
	}
}

// atMirror refuses a request for Wolfi's own host, and has d answer any other.
type atMirror struct {
	*databases

	t *testing.T
}

func (a atMirror) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "packages.wolfi.dev" {
		a.t.Errorf("Wolfi was asked for %s", r.URL)
	}

	return a.databases.RoundTrip(r)
}

// The repository that the policy names has the security database and the indexes read from it,
// and Wolfi's is not asked when it fails.
func TestFetchFixes_Registry(t *testing.T) {
	rules, err := policy.Read("packageRules:\n- {description: why, matchDatasources: [apk], " +
		"registryUrls: ['https://apk.example.com/os?arch=x86_64']}\n")
	if err != nil {
		t.Fatal(err)
	}

	for _, failing := range []string{"", securityPath, indexPath, otherIndex} {
		d := &databases{
			security: map[string]map[string][]string{gitPackage: {gitFix: {loneCVE}}},
			index:    map[string][]string{gitPackage: {gitFix}}, failing: failing,
		}

		fixes, err := FetchFixes(policy.With(t.Context(), rules),
			&http.Client{Transport: atMirror{d, t}}, map[string][]string{gitPackage: {"2.48.0-r0"}})

		switch {
		case failing == "" && (err != nil || len(fixes.Packages[gitPackage]) != 1):
			t.Errorf("FetchFixes = %+v, %v; want the mirror's fix", fixes, err)
		case failing != "" && (err == nil || !strings.Contains(err.Error(), "apk.example.com"+failing)):
			t.Errorf("FetchFixes with %s down = %v; want an error naming it", failing, err)
		}
	}
}
