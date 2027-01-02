// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package osv

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// counted orders versions that are an r and a number, which are no semantic ones: r9 is below
// r10. It reads r010 as r10.
func counted(a, b string) (int, error) {
	var of [2]int

	for i, version := range []string{a, b} {
		number, ok := strings.CutPrefix(version, "r")

		n, err := strconv.Atoi(number)
		if err != nil || !ok {
			return 0, fmt.Errorf("%q is no r and a number", version)
		}

		of[i] = n
	}

	return cmp.Compare(of[0], of[1]), nil
}

// Versions of the tests, in order.
const ninth, tenth, twelfth = "r9", "r10", "r12"

// at is a package of the tests at version.
func at(version string) Package { return Package{Ecosystem: Go, Name: xnet, Version: version} }

// orderedVulns returns vulnerabilities of the package in such versions, of which the last
// names some.
func orderedVulns() []*Vulnerability {
	named := vuln("M", xnet, semverRange("+r1", "-r3"))
	named.Affected[0].Versions = []string{"r2", "r010", "before r1"}

	return []*Vulnerability{
		vuln("A", xnet, semverRange("-"+tenth, "+0")),
		vuln("B", xnet, semverRange("+0", "-"+twelfth)),
		vuln("C", xnet, semverRange("+"+twelfth, "=r20")),
		named,
	}
}

// An Order finds what affects a version as the functions do of semantic ones.
func TestOrder(t *testing.T) {
	vulns := orderedVulns()

	for version, want := range map[string][]string{
		"r0": {"A", "B"}, "r2": {"A", "B", "M"}, ninth: {"A", "B"}, tenth: {"B", "M"}, "r11": {"B"},
		twelfth: {"C"}, "r20": {"C"}, "r21": nil,
	} {
		if got, err := Order(counted).Affecting(at(version), vulns); err != nil ||
			!slices.Equal(got, want) {
			t.Errorf("Affecting %s = %q, %v; want %q", version, got, err, want)
		}
	}

	if got, err := Order(counted).Naming(at(tenth), vulns); err != nil ||
		!slices.Equal(got, []string{"M"}) {
		t.Errorf("Naming r10 = %q, %v; want M", got, err)
	}

	if got, err := Order(counted).Refusal(at(tenth), vulns); err != nil ||
		!strings.HasPrefix(got, "M names") {
		t.Errorf("Refusal of r10 = %q, %v; want M to name it", got, err)
	}

	// A version from before the ecosystem wrote them so stays named.
	left, err := Order(counted).Unranged(&vulns[3].Affected[0])
	if want := []string{"r010", "before r1"}; err != nil || !slices.Equal(left, want) {
		t.Errorf("Unranged = %q, %v; want %q", left, err, want)
	}
}

// An Order finds the fixes above a version, the smallest first.
func TestOrder_Fixes(t *testing.T) {
	vulns := orderedVulns()

	if got, err := Order(counted).FixWithin(at(ninth), vulns[:2], nil); err != nil || got != twelfth {
		t.Errorf("FixWithin of r9 = %s, %v; want r12", got, err)
	}

	one := []*Vulnerability{vuln("A", xnet, semverRange("+0", "-"+tenth, "-"+ninth))}
	if got, err := Order(counted).FixWithin(at("r8"), one, nil); err != nil || got != ninth {
		t.Errorf("FixWithin of r8 = %s, %v; want the smaller of r9 and r10", got, err)
	}

	got, err := Order(counted).Trades(at(ninth), vulns[:3])
	if err != nil || len(got) != 2 || got[0].Version != tenth || got[1].Version != twelfth {
		t.Errorf("Trades of r9 = %+v, %v; want r10 and then r12", got, err)
	}
}

// A version that an Order can't read fails each, and never reads as one that nothing affects.
func TestOrder_Unread(t *testing.T) {
	good, bad := at("r1"), at("latest")
	vulns := []*Vulnerability{vuln("A", xnet, semverRange("+0", "-"+tenth))}
	unread := []*Vulnerability{vuln("A", xnet, semverRange("+0", "-10"))}

	for name, c := range map[string]struct {
		p     Package
		vulns []*Vulnerability
	}{"the package's": {bad, vulns}, "the fix": {good, unread}} {
		_, affecting := Order(counted).Affecting(c.p, c.vulns)
		_, naming := Order(counted).Naming(c.p, c.vulns)
		_, refusal := Order(counted).Refusal(c.p, c.vulns)
		_, fix := Order(counted).FixWithin(c.p, c.vulns, nil)
		_, trades := Order(counted).Trades(c.p, c.vulns)

		for of, err := range map[string]error{
			"Affecting": affecting, "Naming": naming, "Refusal": refusal, "FixWithin": fix,
			"Trades": trades,
		} {
			if err == nil || !strings.Contains(err.Error(), "no r and a number") {
				t.Errorf("%s with %s version unread: %v; want its error", of, name, err)
			}
		}
	}

	a := &unread[0].Affected[0]
	a.Versions = []string{"r1"}

	if got, err := Order(counted).Unranged(a); err == nil {
		t.Errorf("Unranged = %q; want the error of the range", got)
	}
}

// A copy's fixes are compared by its Order: one that moves to a release below the fix never
// was right, and one above it may have been.
func TestDifferences_Order(t *testing.T) {
	const before = "2026-01-01T00:00:00Z"

	moved := func(to string) *Vulnerability {
		v := vuln("A", xnet, semverRange("+0", "-"+ninth))
		v.Modified = before
		v.Affected[0].Ranges[0].Events[1] = v.Affected[0].Ranges[0].Events[1].FixedBy(to)

		return v
	}

	for had, c := range map[string]struct{ says, err string }{
		tenth:    {},
		"r8":     {says: "which is below it"},
		"latest": {err: "no r and a number"},
	} {
		records := &Copy{
			Records: []*Vulnerability{moved(had)}, Ecosystem: Go, Order: counted,
			Made:   time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			Covers: func(string) bool { return true },
			Release: func(context.Context, string, string) (Release, error) {
				return Release{Out: true, Withdrawn: true}, nil
			},
		}

		got, err := records.Differences(t.Context(), nil, []*Vulnerability{moved("r11")})

		switch {
		case c.err != "":
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v; want an error that says %q", had, err, c.err)
			}
		case err != nil || len(got) != 1 || !strings.Contains(got[0].Says, c.says):
			t.Errorf("%s: %+v, %v; want a difference that says %q", had, got, err, c.says)
		case c.says == "" && got[0].Since == "":
			// r10 is a release below r11, so only its withdrawal, or r11's date, excuses it.
			t.Errorf("%s: %+v; want it excused", had, got)
		}
	}
}

// A record that osv.dev withdrew is compared without the versions that its ranges have by the
// Order, as the copy has it.
func TestDifferences_OrderWithdrawn(t *testing.T) {
	had := vuln("A", xnet, semverRange("+0", "-"+tenth))

	whole := vuln("A", xnet, semverRange("+0", "-"+tenth))
	whole.Affected[0].Versions, whole.Withdrawn = []string{ninth}, "2026-02-01T00:00:00Z"

	body, err := json.Marshal(whole)
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body))),
		}, nil
	})}

	records := &Copy{
		Records: []*Vulnerability{had}, Ecosystem: Go, Order: counted,
		Covers: func(string) bool { return true },
		Release: func(context.Context, string, string) (Release, error) {
			return Release{Out: true}, nil
		},
	}

	got, err := records.Differences(t.Context(), client, nil)
	if err != nil || len(got) != 1 || !strings.Contains(got[0].Says, "withdrew") {
		t.Errorf("Differences = %+v, %v; want one that says it was withdrawn", got, err)
	}
}

// The start of all versions is equal to itself and below every other, and the first version
// that can't be read is the one that is told.
func TestReading_Compare(t *testing.T) {
	r := &reading{order: counted}

	for _, c := range []struct {
		a, b string
		want int
	}{
		{start, start, 0}, {start, ninth, -1}, {ninth, start, 1}, {ninth, tenth, -1},
	} {
		if got := r.compare(c.a, c.b); got != c.want || r.err != nil {
			t.Errorf("compare(%s, %s) = %d, %v; want %d", c.a, c.b, got, r.err, c.want)
		}
	}

	r.compare("first", ninth)
	r.compare("second", ninth)
	r.compare(ninth, tenth)

	if r.err == nil || !strings.Contains(r.err.Error(), "first") {
		t.Errorf("the error is %v; want the first one", r.err)
	}
}

// A version that fixes nothing more than a smaller one is no trade, and nor is the
// package's own version, which a record may name as a fix.
func TestTrades_Nothing(t *testing.T) {
	vulns := []*Vulnerability{
		vuln("A", xnet, semverRange("+0", "-"+ninth)),
		vuln("B", xnet, semverRange("+0", "-"+tenth)),
		vuln("C", xnet, semverRange("+"+ninth, "-"+twelfth)),
		vuln("D", xnet, semverRange("+0")),
	}

	got, err := Order(counted).Trades(at(ninth), vulns)
	if err != nil || len(got) != 2 || got[0].Version != tenth || got[1].Version != twelfth {
		t.Errorf("Trades of r9 = %+v, %v; want r10 and r12", got, err)
	}

	fixed := vuln("C", xnet, semverRange("+"+ninth, "-r11", "+r11", "-"+twelfth))

	got, err = Order(counted).Trades(at(ninth), []*Vulnerability{vulns[1], fixed, vulns[3]})
	if err != nil || len(got) != 2 {
		t.Errorf("Trades of r9 = %+v, %v; want none that fixes nothing", got, err)
	}

	if above := (&reading{order: counted}).fixesAbove(at(ninth), vulns); !slices.Equal(
		above, []string{tenth, twelfth}) {
		t.Errorf("fixesAbove = %q; want r10 and r12", above)
	}
}
