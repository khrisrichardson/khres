// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package osv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/mod/semver"
)

const (
	xnet = "golang.org/x/net"
	// netVersion is a version of x/net two vulnerabilities affect, and
	// netFix the version that fixes them.
	netVersion = "v0.61.0"
	netFix     = "0.62.0"
	afterFix   = "0.63.0"
	// untaggedFix is a fix from before its module had a release.
	untaggedFix = "0.0.0-20190125091013-d26f9f9a57f3"
	// batchPath is the path of osv.dev's batch query.
	batchPath = "/v1/querybatch"
	// curlName and wolfiVersion name a Wolfi package.
	curlName     = "curl"
	wolfiVersion = "1.2.3-r4"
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

// endingAtFix returns a range from the first version to netFix, with release to move to.
func endingAtFix(release string) Range {
	r := semverRange("+0", "-"+netFix)
	r.Events[1] = r.Events[1].FixedBy(release)

	return r
}

// TestAffects checks each kind of bound, a fix that is no release to move to, one from before
// the first release, a version with and without its v, and that a range ordered by git commit
// affects nothing.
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
		{endingAtFix(afterFix), netVersion, true},
		{endingAtFix(afterFix), netFix, false},
		{endingAtFix(""), netVersion, true},
		{endingAtFix(""), "v0.62.5", false},
		{semverRange("+0", "-"+untaggedFix), "v0.0.0-20180101000000-aaaaaaaaaaaa", true},
		{semverRange("+0", "-"+untaggedFix), untaggedFix, false},
		{semverRange("+0", "-"+untaggedFix), "v0.0.0", false},
		{semverRange("+0", "-"+untaggedFix), netVersion, false},
		{Range{Type: "GIT", Events: []Event{{Introduced: "0"}}}, "v1.0.0", false},
	} {
		if got := new(reading).within(&c.r, c.version); got != c.want {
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
			vuln("B", xnet, semverRange("+0", "-"+afterFix)),
		}, afterFix, true},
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
		{"a release instead of the fix", []*Vulnerability{
			vuln("A", xnet, endingAtFix(afterFix)),
		}, afterFix, true},
		{"itself instead of the fix", []*Vulnerability{
			vuln("A", xnet, endingAtFix(netFix)),
		}, netFix, true},
		{"none instead of the fix", []*Vulnerability{
			vuln("A", xnet, endingAtFix("")),
		}, "", false},
		{"past one fixed before any release", []*Vulnerability{
			vuln("A", xnet, semverRange("+0", "-"+netFix)),
			vuln("B", xnet, semverRange("+0", "-"+untaggedFix)),
		}, netFix, true},
	} {
		got, ok := Fix(p, c.vulns)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: Fix = %q, %v, want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

// TestFixWithin checks that a package goes to the smallest allowed version that the fewest
// vulnerabilities affect, and stays when none it may take has fewer.
func TestFixWithin(t *testing.T) {
	const middle, highest = "0.62.1", "0.63.1"

	p := Package{Ecosystem: Go, Name: xnet, Version: netVersion}
	vulns := []*Vulnerability{
		vuln("A", xnet, semverRange("+0", "-"+netFix)),
		vuln("B", xnet, semverRange("+0", "-"+middle)),
		vuln("C", xnet, semverRange("+0", "-"+highest)),
		vuln("D", xnet, semverRange("+0", "-0.60.0")),
	}

	for _, c := range []struct {
		name, highest, want string
		left                []string
	}{
		{"any", highest, highest, nil},
		{"part of the way", middle, middle, []string{"C"}},
		{"nowhere", netVersion, netVersion, []string{"A", "B", "C"}},
	} {
		got := FixWithin(p, vulns, func(version string) bool {
			return semver.Compare(canonical(version), canonical(c.highest)) <= 0
		})
		if left := Affecting(p.at(got), vulns); got != c.want || !slices.Equal(left, c.left) {
			t.Errorf("%s: FixWithin = %s, which %v affect; want %s and %v",
				c.name, got, left, c.want, c.left)
		}
	}

	brings := []*Vulnerability{vulns[0], vuln("E", xnet, semverRange("+"+netFix, "-1.0.0"))}
	if got := FixWithin(p, brings, func(v string) bool { return v == netFix }); got != netVersion {
		t.Errorf("FixWithin = %s, which has as many vulnerabilities; want the package to stay", got)
	}
}

// A record that names versions affects those beside what its ranges include. Naming returns
// it only for a version that no range of it includes, whichever way the version is written,
// and Unranged only such versions. A fix that a record names is passed over.
func TestVersionsNamed(t *testing.T) {
	const malicious, both = "0.62.0", "0.60.5"

	named := vuln("M", xnet, semverRange("+0.60.0", "-0.61.0"))
	named.Affected[0].Versions = []string{both, malicious}

	if got := named.Affected[0].Unranged(); !slices.Equal(got, []string{malicious}) {
		t.Errorf("Unranged = %q; want %s alone", got, malicious)
	}

	for version, want := range map[string]struct{ affecting, naming []string }{
		malicious:       {[]string{"M"}, []string{"M"}},
		"v" + malicious: {[]string{"M"}, []string{"M"}},
		both:            {[]string{"M"}, nil},
		"0.63.0":        {nil, nil},
	} {
		p, vulns := Package{Ecosystem: Go, Name: xnet, Version: version}, []*Vulnerability{named}
		if a, n := Affecting(p, vulns), Naming(p, vulns); !slices.Equal(a, want.affecting) ||
			!slices.Equal(n, want.naming) {
			t.Errorf("%s: Affecting = %q, Naming = %q; want %q and %q",
				version, a, n, want.affecting, want.naming)
		}
	}

	p := Package{Ecosystem: Go, Name: xnet, Version: "0.60.0"}
	vulns := []*Vulnerability{named, vuln("A", xnet, semverRange("+0", "-"+malicious, "-0.62.2"))}

	if got, _ := Fix(p, vulns); got != "0.62.2" {
		t.Errorf("Fix = %s; want 0.62.2, since a record names %s", got, malicious)
	}

	if got := FixWithin(p, vulns, nil); got != "0.62.2" {
		t.Errorf("FixWithin = %s; want 0.62.2, as Fix returns", got)
	}
}

// A version that a record names is what FixWithin returns when none is as good, for a caller
// to refuse, and one of a trade never is. A trade is a version that fixes one and has another.
func TestRefusal(t *testing.T) {
	const malicious, higher = "0.62.0", "0.64.0"

	named := vuln("M", xnet)
	named.Affected[0].Versions = []string{malicious}

	p := Package{Ecosystem: Go, Name: xnet, Version: "0.60.0"}
	alone := []*Vulnerability{
		named,
		vuln("A", xnet, semverRange("+0", "-"+malicious)),
		vuln("B", xnet, semverRange("+0", "-"+higher)),
		vuln("C", xnet, semverRange("+0.63.0")),
	}

	// Free of A, it has B left, as the higher one has C.
	if got := FixWithin(p, alone, nil); got != higher {
		t.Errorf("FixWithin = %s; want %s, which no record names", got, higher)
	}

	if got := FixWithin(p, alone[:2], nil); got != malicious ||
		Refusal(p.at(got), alone) != "M names that version: pin another" {
		t.Errorf("FixWithin = %s, refused with %q; want %s, refused for M",
			got, Refusal(p.at(got), alone), malicious)
	}

	if why := Refusal(p, alone); why != "" {
		t.Errorf("Refusal of %s = %q; want none", p.Version, why)
	}

	if got := Trades(p, alone[:2]); len(got) != 0 {
		t.Errorf("Trades = %+v; want none, since a record names %s", got, malicious)
	}

	got := Trades(p, alone[2:])
	if len(got) != 1 || got[0].Version != higher || !slices.Equal(got[0].Fixes, []string{"B"}) ||
		!slices.Equal(got[0].Has, []string{"C"}) {
		t.Errorf("Trades = %+v; want %s, which fixes B and has C", got, higher)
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
		case batchPath:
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

	wantReads := map[string]int{"POST " + batchPath: 1, "GET /v1/vulns/GO-1": 1}
	if !maps.Equal(reads, wantReads) {
		t.Errorf("requests = %v, want %v", reads, wantReads)
	}

	if _, err := Fixes(context.Background(), nil, nil); err == nil {
		t.Error("Fixes with no client succeeded")
	}
}

// The batch query is marked as safe to repeat, which net/http does not send, and can
// give its body again.
func TestQueryRepeats(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if mark, ok := req.Header["Idempotency-Key"]; !ok || len(mark) > 0 {
			t.Errorf("Idempotency-Key = %q, %v; want it with no value", mark, ok)
		}

		first, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}

		body, err := req.GetBody()
		if err != nil {
			t.Fatal(err)
		}

		if again, err := io.ReadAll(body); err != nil || !bytes.Equal(again, first) {
			t.Errorf("the body again is %q, %v; want %q", again, err, first)
		}

		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"results":[{}]}`)),
		}, nil
	})}

	curl := Package{Ecosystem: Wolfi, Name: curlName, Version: wolfiVersion}
	if _, err := Known(t.Context(), client, []Package{curl}); err != nil {
		t.Fatal(err)
	}
}

// Known asks osv.dev once, in any ecosystem, and reads no record: osv.dev
// decides which versions are affected. Each affected package lists each ID
// once, in order, and an unaffected one is left out.
func TestKnown(t *testing.T) {
	var paths []string

	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.Method+" "+req.URL.Path)

		var in struct {
			Queries []struct {
				Package struct {
					Ecosystem string `json:"ecosystem"`
				} `json:"package"`
				Version string `json:"version"`
			} `json:"queries"`
		}
		if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
			t.Fatal(err)
		}

		if len(in.Queries) != 2 || in.Queries[0].Package.Ecosystem != Wolfi ||
			in.Queries[0].Version != wolfiVersion {
			t.Errorf("queries = %+v", in.Queries)
		}

		body := `{"results":[{"vulns":[{"id":"CGA-2"},{"id":"CGA-1"},{"id":"CGA-2"}]},{}]}`

		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	curl := Package{Ecosystem: Wolfi, Name: curlName, Version: wolfiVersion}
	clean := Package{Ecosystem: CratesIO, Name: "taplo-cli", Version: "0.10.0"}

	got, err := Known(context.Background(), client, []Package{curl, clean})
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || !slices.Equal(got[curl], []string{"CGA-1", "CGA-2"}) {
		t.Errorf("Known = %v", got)
	}

	if want := []string{"POST " + batchPath}; !slices.Equal(paths, want) {
		t.Errorf("requests = %v, want %v", paths, want)
	}

	if _, err := Known(context.Background(), nil, nil); err == nil {
		t.Error("Known with no client succeeded")
	}
}

// TestVersions keys Known's answer by version, leaving out a clean one.
func TestVersions(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		body := `{"results":[{"vulns":[{"id":"CGA-1"}]},{}]}`

		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
		}, nil
	})}

	got, err := Versions(context.Background(), client, Wolfi, curlName,
		[]string{wolfiVersion, "1.2.3-r5"})
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || !slices.Equal(got[wolfiVersion], []string{"CGA-1"}) {
		t.Errorf("Versions = %v", got)
	}
}

// FixedAt returns each affecting vulnerability's fixed versions of the
// package itself, as written, and none for one with no fix yet: a range of
// another ecosystem or package is not the package's.
func TestFixedAt(t *testing.T) {
	const node = "nodejs-26"

	records := map[string]string{
		"/v1/vulns/CGA-1": `{"id":"CGA-1","affected":[` +
			`{"package":{"ecosystem":"Chainguard","name":"nodejs-26"},` +
			`"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"26.16.0-r0"}]}]},` +
			`{"package":{"ecosystem":"Wolfi","name":"nodejs-26"},` +
			`"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"26.15.0-r0"}]}]}]}`,
		"/v1/vulns/CGA-2": `{"id":"CGA-2","affected":[` +
			`{"package":{"ecosystem":"Wolfi","name":"nodejs-26"},` +
			`"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"}]}]}]}`,
	}
	// The records are read concurrently, so the requests are recorded under a
	// lock and compared in sorted order.
	var (
		mu    sync.Mutex
		paths []string
	)

	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		mu.Lock()

		paths = append(paths, req.Method+" "+req.URL.Path)
		mu.Unlock()

		body, ok := records[req.URL.Path]
		if req.URL.Path == batchPath {
			body, ok = `{"results":[{"vulns":[{"id":"CGA-1"},{"id":"CGA-2"}]},{}]}`, true
		}

		if !ok {
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		}

		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	nodejs := Package{Ecosystem: Wolfi, Name: node, Version: "26.14.0-r0"}
	curl := Package{Ecosystem: Wolfi, Name: curlName, Version: "8.23.0-r5"}

	got, err := FixedAt(context.Background(), client, []Package{nodejs, curl})
	if err != nil {
		t.Fatal(err)
	}

	unfixed, listed := got[nodejs]["CGA-2"]
	if len(got) != 1 || len(got[nodejs]) != 2 ||
		!slices.Equal(got[nodejs]["CGA-1"], []string{"26.15.0-r0"}) || !listed || len(unfixed) != 0 {
		t.Errorf("FixedAt = %v", got)
	}

	want := []string{"GET /v1/vulns/CGA-1", "GET /v1/vulns/CGA-2", "POST " + batchPath}

	slices.Sort(paths)

	if !slices.Equal(paths, want) {
		t.Errorf("requests = %v, want %v", paths, want)
	}

	if _, err := FixedAt(context.Background(), nil, nil); err == nil {
		t.Error("FixedAt with no client succeeded")
	}
}

// A record that cannot be read fails the whole answer, rather than leaving a
// vulnerability out of it.
func TestFixedAtFailedRead(t *testing.T) {
	var ids strings.Builder

	for i := range 3 * readers {
		if i > 0 {
			ids.WriteString(",")
		}

		fmt.Fprintf(&ids, `{"id":"CGA-%d"}`, i)
	}

	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == batchPath {
			body := `{"results":[{"vulns":[` + ids.String() + `]}]}`

			return &http.Response{
				StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
			}, nil
		}

		return &http.Response{StatusCode: http.StatusInternalServerError, Body: http.NoBody}, nil
	})}

	pkg := Package{Ecosystem: Wolfi, Name: curlName, Version: "8.23.0-r5"}
	if got, err := FixedAt(context.Background(), client, []Package{pkg}); err == nil {
		t.Errorf("FixedAt = %v, want an error", got)
	}
}

// Fixes refuses an ecosystem whose versions it cannot order, before it asks
// osv.dev anything.
func TestFixesRefusesUnorderedEcosystem(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		t.Errorf("unexpected %s %s", req.Method, req.URL)

		return nil, io.EOF
	})}

	wolfi := Package{Ecosystem: Wolfi, Name: curlName, Version: wolfiVersion}
	if _, err := Fixes(context.Background(), client, []Package{wolfi}); err == nil {
		t.Error("Fixes took a Wolfi package")
	}
}

// Vulnerabilities asks for a package with no version without one, so osv.dev
// names every vulnerability of the package, and returns each record with its
// modified time.
func TestVulnerabilities(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var body string

		switch req.URL.Path {
		case batchPath:
			var in struct {
				Queries []map[string]any `json:"queries"`
			}
			if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
				t.Fatal(err)
			}

			if _, versioned := in.Queries[0]["version"]; versioned || len(in.Queries) != 1 {
				t.Errorf("queries = %+v, want one with no version", in.Queries)
			}

			body = `{"results":[{"vulns":[{"id":"GO-1"}]}]}`
		case "/v1/vulns/GO-1":
			body = `{"id":"GO-1","modified":"2026-12-16T21:59:06Z","affected":[]}`
		default:
			t.Errorf("unexpected %s %s", req.Method, req.URL)
		}

		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	net := Package{Ecosystem: Go, Name: xnet}

	got, err := Vulnerabilities(context.Background(), client, []Package{net})
	if err != nil {
		t.Fatal(err)
	}

	if len(got[net]) != 1 || got[net][0].Modified != "2026-12-16T21:59:06Z" {
		t.Errorf("Vulnerabilities = %v, want GO-1 with its modified time", got)
	}

	if _, err := Vulnerabilities(context.Background(), nil, nil); err == nil {
		t.Error("Vulnerabilities with no client succeeded")
	}
}

// A package that is asked about twice has each of its vulnerabilities once.
func TestVulnerabilities_Twice(t *testing.T) {
	client := answering(map[string]string{
		batchPath:        `{"results":[{"vulns":[{"id":"GO-2"}]},{"vulns":[{"id":"GO-2"}]}]}`,
		"/v1/vulns/GO-2": `{"id":"GO-2","affected":[]}`,
	})
	net := Package{Ecosystem: Go, Name: xnet}

	got, err := Vulnerabilities(t.Context(), client, []Package{net, net})
	if err != nil || len(got[net]) != 1 {
		t.Errorf("Vulnerabilities = %v, %v; want GO-2 once", got, err)
	}
}

// An answer of the largest size is read, and one a byte larger is refused, never cut short.
func TestLimit(t *testing.T) {
	const empty = `{"results":[{}]}`

	for more, refused := range map[int]bool{0: false, 1: true} {
		client := answering(map[string]string{
			batchPath: empty + strings.Repeat(" ", limit-len(empty)+more),
		})

		_, err := Known(t.Context(), client, []Package{{Ecosystem: Go, Name: xnet}})
		if (err != nil) != refused || refused && !strings.Contains(err.Error(), "larger than") {
			t.Errorf("an answer %d over the limit: %v; want it refused: %t", more, err, refused)
		}
	}
}

// answering returns a client that answers each path with what bodies has of it.
func answering(bodies map[string]string) *http.Client {
	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(bodies[req.URL.Path])),
		}, nil
	})}
}

// Fixed names each vulnerability that affects the version, with what fixes it, a release to
// move to or not, and no other.
func TestFixed(t *testing.T) {
	const above, unfixed, below, other, ends = "ABOVE", "UNFIXED", "BELOW", "OTHER", "ENDS"

	got := Fixed(Package{Ecosystem: Go, Name: xnet, Version: netVersion}, []*Vulnerability{
		vuln(above, xnet, semverRange("+0", "-"+netFix)),
		vuln(unfixed, xnet, semverRange("+0")),
		vuln(below, xnet, semverRange("+0", "-0.9.0")),
		vuln(other, curlName, semverRange("+0", "-"+netFix)),
		vuln(ends, xnet, endingAtFix(afterFix)),
	})
	if want := map[string][]string{above: {netFix}, unfixed: nil, ends: {netFix}}; !maps.EqualFunc(
		got, want, slices.Equal) {
		t.Errorf("Fixed = %v, want %v", got, want)
	}
}

// pages is an http.RoundTripper that answers a query about a package with the page its token
// names, and every other request with 404.
type pages struct {
	byToken map[string]string
	asked   []string
}

func (p *pages) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("reading the query: %w", err)
	}

	p.asked = append(p.asked, r.Method+" "+r.URL.Path+" "+string(body))

	var query struct {
		Token string `json:"page_token"`
	}
	if err := json.Unmarshal(body, &query); err != nil {
		return nil, fmt.Errorf("parsing the query: %w", err)
	}

	status := http.StatusOK

	page, ok := p.byToken[query.Token]
	if !ok || r.URL.Path != "/v1/query" {
		status = http.StatusNotFound
	}

	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(page)), Request: r,
	}, nil
}

// OfPackage reads every page of a package's records, whole, and returns none of them when it
// can't read one.
func TestOfPackage(t *testing.T) {
	const (
		one    = "CGA-1"
		first  = `{"vulns":[{"id":"` + one + `","upstream":["CVE-1"]}],"next_page_token":"b"}`
		query  = `POST /v1/query {"package":{"ecosystem":"Wolfi","name":"curl"}`
		second = `{"vulns":[{"id":"CGA-2"}]}`
	)

	for name, c := range map[string]struct {
		byToken map[string]string
		ids     []string
		asked   []string
	}{
		"two pages": {
			byToken: map[string]string{"": first, "b": second},
			ids:     []string{one, "CGA-2"}, asked: []string{query + "}", query + `,"page_token":"b"}`},
		},
		"none known":          {byToken: map[string]string{"": "{}"}, asked: []string{query + "}"}},
		"a page is missing":   {byToken: map[string]string{"": first}},
		"a page is no JSON":   {byToken: map[string]string{"": first, "b": "<html>"}},
		"a page names itself": {byToken: map[string]string{"": first, "b": first}},
		"nothing is answered": {},
	} {
		p := &pages{byToken: c.byToken}

		got, err := OfPackage(t.Context(), &http.Client{Transport: p}, Wolfi, curlName)
		if c.asked == nil {
			if err == nil || got != nil {
				t.Errorf("%s: OfPackage = %v, %v; want an error", name, got, err)
			}

			continue
		}

		var ids []string
		for _, v := range got {
			ids = append(ids, v.ID)
		}

		if err != nil || !slices.Equal(ids, c.ids) || !slices.Equal(p.asked, c.asked) {
			t.Errorf("%s: OfPackage = %v, %v after %q; want %v after %q",
				name, ids, err, p.asked, c.ids, c.asked)
		}

		if len(got) > 0 && !slices.Equal(got[0].Upstream, []string{"CVE-1"}) {
			t.Errorf("%s: the first record is about %v, want CVE-1", name, got[0].Upstream)
		}
	}

	if _, err := OfPackage(t.Context(), nil, Wolfi, curlName); err == nil {
		t.Error("OfPackage with no client succeeded")
	}
}

// A record is of a malicious release by the start of its ID alone.
func TestIsMalicious(t *testing.T) {
	for id, want := range map[string]bool{
		"MAL-2025-46966": true, "GHSA-0000-MAL-0000": false, "MALICE-1": false, "": false,
	} {
		if got := IsMalicious(id); got != want {
			t.Errorf("IsMalicious(%q) = %t, want %t", id, got, want)
		}
	}
}
