// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package osv

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
)

const (
	xnet = "golang.org/x/net"
	// netVersion is a version of x/net two vulnerabilities affect, and
	// netFix the version that fixes them.
	netVersion = "v0.61.0"
	netFix     = "0.62.0"
)

// semverRange returns a SEMVER range of events, each "+v" for introduced, "-v"
// for fixed and "=v" for last_affected.
func semverRange(events ...string) Range {
	r := Range{Type: "SEMVER"}
	for _, e := range events {
		switch e[0] {
		case '+':
			r.Events = append(r.Events, Event{Introduced: e[1:]})
		case '-':
			r.Events = append(r.Events, Event{Fixed: e[1:]})
		case '=':
			r.Events = append(r.Events, Event{LastAffected: e[1:]})
		}
	}
	return r
}

// vuln returns a vulnerability of the Go module name with ranges.
func vuln(id, name string, ranges ...Range) *Vulnerability {
	a := Affected{Ranges: ranges}
	a.Package.Ecosystem = Go
	a.Package.Name = name
	return &Vulnerability{ID: id, Affected: []Affected{a}}
}

// TestAffects checks each kind of bound, a version with and without its v,
// and that a range ordered by git commit affects nothing.
func TestAffects(t *testing.T) {
	for _, c := range []struct {
		r       Range
		version string
		want    bool
	}{
		{semverRange("+0", "-"+netFix), netVersion, true},
		{semverRange("+0", "-"+netFix), netFix, false},
		{semverRange("+0.50.0", "-"+netFix), "v0.49.0", false},
		{semverRange("+0", "=1.2.0"), "v1.2.0", true},
		{semverRange("+0", "=1.2.0"), "v1.2.1", false},
		{semverRange("+1.0.0", "-1.1.0", "+1.3.0", "-1.4.0"), "v1.2.0", false},
		{semverRange("+1.0.0", "-1.1.0", "+1.3.0", "-1.4.0"), "v1.3.5", true},
		{Range{Type: "GIT", Events: []Event{{Introduced: "0"}}}, "v1.0.0", false},
	} {
		if got := c.r.affects(c.version); got != c.want {
			t.Errorf("%+v affects %s = %v, want %v", c.r.Events, c.version, got, c.want)
		}
	}
}

// TestFix checks that the fix is the smallest version clearing every
// vulnerability, that a pseudo-version fix is returned as osv.dev writes it,
// and that a package nothing affects, or nothing fixes, has none.
func TestFix(t *testing.T) {
	p := Package{Ecosystem: Go, Name: xnet, Version: netVersion}
	for _, c := range []struct {
		name  string
		vulns []*Vulnerability
		want  string
		ok    bool
	}{
		{"one", []*Vulnerability{vuln("A", xnet, semverRange("+0", "-"+netFix))}, netFix, true},
		{"the larger of two", []*Vulnerability{
			vuln("A", xnet, semverRange("+0", "-"+netFix)),
			vuln("B", xnet, semverRange("+0", "-0.63.0")),
		}, "0.63.0", true},
		{"past one a fix brings in", []*Vulnerability{
			vuln("A", xnet, semverRange("+0", "-"+netFix)),
			vuln("B", xnet, semverRange("+0.62.0", "-0.62.1")),
		}, "0.62.1", true},
		{"pseudo-version", []*Vulnerability{
			vuln("A", xnet, semverRange("+0", "-0.61.1-0.20261009181718-2f1f834330b2")),
		}, "0.61.1-0.20261009181718-2f1f834330b2", true},
		{"not affected", []*Vulnerability{vuln("A", xnet, semverRange("+0", "-0.60.0"))}, "", false},
		{"another package", []*Vulnerability{
			vuln("A", "golang.org/x/crypto", semverRange("+0", "-1.0.0")),
		}, "", false},
		{"no fix", []*Vulnerability{vuln("A", xnet, semverRange("+0"))}, "", false},
	} {
		got, ok := Fix(p, c.vulns)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: Fix = %q, %v, want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

// roundTrip answers a request with a function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// TestFixes checks Fixes against a stand-in osv.dev: one batch query, each
// vulnerability read once though two packages share it, and only the
// affected package fixed.
func TestFixes(t *testing.T) {
	affected := func(ecosystem, name, fixed string) string {
		return `{"package":{"ecosystem":"` + ecosystem + `","name":"` + name + `"},` +
			`"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"` + fixed + `"}]}]}`
	}
	record := `{"id":"GO-1","affected":[` + affected(Go, xnet, netFix) + `,` +
		affected(Npm, "katex", "0.18.2") + `]}`
	reads := map[string]int{}
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		reads[req.Method+" "+req.URL.Path]++
		var body string
		switch req.URL.Path {
		case "/v1/querybatch":
			var in struct {
				Queries []struct {
					Version string `json:"version"`
				} `json:"queries"`
			}
			if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
				t.Fatal(err)
			}
			if len(in.Queries) != 3 || in.Queries[0].Version != netVersion[1:] {
				t.Errorf("queries = %+v", in.Queries)
			}
			body = `{"results":[{"vulns":[{"id":"GO-1"}]},{},{"vulns":[{"id":"GO-1"}]}]}`
		case "/v1/vulns/GO-1":
			body = record
		default:
			t.Errorf("unexpected %s %s", req.Method, req.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	net := Package{Ecosystem: Go, Name: xnet, Version: netVersion}
	mod := Package{Ecosystem: Go, Name: "golang.org/x/mod", Version: "v0.43.0"}
	katex := Package{Ecosystem: Npm, Name: "katex", Version: "0.16.47"}
	got, err := Fixes(context.Background(), client, []Package{net, mod, katex})
	if err != nil {
		t.Fatal(err)
	}
	want := map[Package]string{net: netFix, katex: "0.18.2"}
	if !maps.Equal(got, want) {
		t.Errorf("Fixes = %v, want %v", got, want)
	}
	wantReads := map[string]int{"POST /v1/querybatch": 1, "GET /v1/vulns/GO-1": 1}
	if !maps.Equal(reads, wantReads) {
		t.Errorf("requests = %v, want %v", reads, wantReads)
	}
	if _, err := Fixes(context.Background(), nil, nil); err == nil {
		t.Error("Fixes with no client succeeded")
	}
}
