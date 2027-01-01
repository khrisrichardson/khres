// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"
)

// TestFixesIn checks that fixesIn keeps reached findings a tagged release
// fixes, once per vulnerability and module, at the highest version named.
func TestFixesIn(t *testing.T) {
	const xnet = "golang.org/x/net"

	stream := strings.Join([]string{
		`{"config":{"protocol_version":"v1.0.0"}}`,
		`{"finding":{"osv":"GO-2","fixed_version":"v0.63.0","trace":[{"module":"` + xnet +
			`","function":"F"}]}}`,
		`{"finding":{"osv":"GO-2","fixed_version":"v0.64.0","trace":[{"module":"` + xnet +
			`","function":"G"}]}}`,
		`{"finding":{"osv":"GO-1","fixed_version":"v1.27.5","trace":[{"module":"stdlib",` +
			`"function":"H"}]}}`,
		`{"finding":{"osv":"GO-3","fixed_version":"v0.1.0","trace":[{"module":"m"}]}}`,
		`{"finding":{"osv":"GO-4","fixed_version":"v0.1.1-0.20261009181718-2f1f834330b2",` +
			`"trace":[{"module":"m","function":"F"}]}}`,
	}, "\n")

	got, err := fixesIn(strings.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}

	want := []Fix{{"GO-1", "stdlib", "v1.27.5"}, {"GO-2", xnet, "v0.64.0"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("fixesIn = %+v, want %+v", got, want)
	}
}

// What a binary may reach has a fix to take too.
func TestFixesInUnknown(t *testing.T) {
	got, err := fixesIn(strings.NewReader(unnamedStream))
	if want := []Fix{{go1, "m", "v1.20.2"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("fixesIn = %+v, %v, want %+v", got, err, want)
	}
}

// TestUnfixedIn checks that unfixedIn keeps what fixesIn leaves out: each
// reached vulnerability no finding of which a tagged release fixes, once. One
// an untagged commit fixes is unfixed, one another finding fixes is not, and a
// stream with nothing scanned is an error.
func TestUnfixedIn(t *testing.T) {
	const reached = `"trace":[{"module":"m","function":"F"}]}}`

	stream := strings.Join([]string{
		`{"config":{"protocol_version":"v1.0.0"}}`,
		`{"finding":{"osv":"GO-4","fixed_version":"v0.1.1-0.20261009181718-2f1f834330b2",` + reached,
		`{"finding":{"osv":"GO-2",` + reached,
		`{"finding":{"osv":"GO-2",` + reached,
		`{"finding":{"osv":"GO-1",` + reached,
		`{"finding":{"osv":"GO-1","fixed_version":"v0.2.0",` + reached,
		`{"finding":{"osv":"GO-3","trace":[{"module":"m"}]}}`,
	}, "\n")

	got, err := unfixedIn(strings.NewReader(stream))
	if want := []string{"GO-2", go4}; err != nil || !slices.Equal(got, want) {
		t.Errorf("unfixedIn = %q, %v, want %q", got, err, want)
	}

	if _, err := unfixedIn(strings.NewReader("")); err == nil {
		t.Error("unfixedIn of nothing scanned gave no error")
	}
}
