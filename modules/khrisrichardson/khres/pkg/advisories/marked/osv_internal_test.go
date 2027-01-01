// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marked

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// The package these tests pin, the file that pins it, its version there, and later ones of
// it: two of the same major version and one of each of the next two. aRule is why a pin stays.
const (
	widget = "@example/widget"
	file   = "a/tools.yaml"
	first  = "1.0.0"
	second = "1.2.0"
	third  = "1.3.0"
	major  = "2.0.0"
	last   = "3.0.0"
	aRule  = "a rule"
	pinned = "widget: " + first + " # pin: pkg:npm/%40example/widget\n"
)

// npm is the ecosystem these tests judge, whose registry has a withdrawn 1.2.0.
var npm = OSV{
	Ecosystem: osv.Npm,
	Packages:  (*marker.Pin).Npm,
	Releases: func(context.Context, string) ([]Release, error) {
		return []Release{
			{Version: first},
			{Version: second, Withdrawn: true},
			{Version: major},
			{Version: "1.10.0"},
			{Version: "1.3.0-rc.1"},
			{Version: third},
			{Version: last, Withdrawn: true},
		}, nil
	},
}

// vulnerable returns the record id of a vulnerability of the package name of ecosystem, with
// a range that events bound.
func vulnerable(id, ecosystem, name string, events ...osv.Event) *osv.Vulnerability {
	a := osv.Affected{Ranges: []osv.Range{{Type: "SEMVER", Events: events}}}
	a.Package.Ecosystem, a.Package.Name = ecosystem, name

	return &osv.Vulnerability{ID: id, Modified: "2026-01-0" + id, Affected: []osv.Affected{a}}
}

// since0 returns the events of a range from the first version to each of fixed.
func since0(fixed ...string) []osv.Event {
	events := make([]osv.Event, 0, 1+len(fixed))
	events = append(events, osv.Event{Introduced: "0"})

	for _, version := range fixed {
		events = append(events, osv.Event{Fixed: version})
	}

	return events
}

// raise returns what npm makes of pinned by known, within keeps.
func raise(
	t *testing.T, contents string, keeps advisories.Keeps, known ...*osv.Vulnerability,
) (string, []advisories.Held) {
	t.Helper()

	section, err := json.Marshal(Section{Vulnerabilities: known})
	if err != nil {
		t.Fatal(err)
	}

	got, held, err := npm.RaiseWithin(t.Context(), section,
		&advisories.File{Name: file, Contents: contents}, keeps)
	if err != nil {
		t.Fatal(err)
	}

	return got, held
}

// naming returns the record id of a vulnerability of widget that names versions, and has no
// range.
func naming(id string, versions ...string) *osv.Vulnerability {
	v := vulnerable(id, osv.Npm, widget)
	v.Affected[0].Ranges, v.Affected[0].Versions = nil, versions

	return v
}

// A pin moves to the smallest version that nothing affects, or the fewest vulnerabilities
// do, and what is left is held with no fix. One that nothing affects or that is of another
// kind stays.
func TestRaise(t *testing.T) {
	const crate = "widget: " + first + " # pin: pkg:cargo/widget\n"

	for name, c := range map[string]struct {
		contents, to string
		known        []*osv.Vulnerability
		left, named  []string
	}{
		"two fixes": {pinned, third, []*osv.Vulnerability{
			vulnerable("1", osv.Npm, widget, since0(second)...),
			vulnerable("2", osv.Npm, widget, since0(third)...),
		}, nil, nil},
		"no fix": {pinned, first, []*osv.Vulnerability{
			vulnerable("1", osv.Npm, widget, since0()...),
		}, []string{"1"}, nil},
		"one of two has no fix": {pinned, second, []*osv.Vulnerability{
			vulnerable("1", osv.Npm, widget, since0()...),
			vulnerable("2", osv.Npm, widget, since0(second)...),
		}, []string{"1"}, nil},
		"a version named": {
			pinned, first,
			[]*osv.Vulnerability{naming("1", first, major)},
			[]string{"1"},
			[]string{"1"},
		},
		"a version named, and a fix of another": {pinned, second, []*osv.Vulnerability{
			naming("1", first), vulnerable("2", osv.Npm, widget, since0(second)...),
		}, nil, nil},
		"already fixed": {pinned, first, []*osv.Vulnerability{
			vulnerable("1", osv.Npm, widget, since0("0.9.0")...),
		}, nil, nil},
		"a crate of the name": {crate, first, []*osv.Vulnerability{
			vulnerable("1", osv.Npm, "widget", since0(second)...),
		}, nil, nil},
	} {
		got, held := raise(t, c.contents, nil, c.known...)
		if want := strings.Replace(c.contents, first, c.to, 1); got != want {
			t.Errorf("%s: raised to %q; want %q", name, got, want)
		}

		if len(c.left) == 0 && len(held) == 0 {
			continue
		}

		if len(held) != 1 || held[0].Fix != "" || held[0].Version != c.to ||
			!slices.Equal(held[0].Vulnerabilities, c.left) || !slices.Equal(held[0].Named, c.named) {
			t.Errorf("%s: held %+v; want %v at %s, of which %v name it",
				name, held, c.left, c.to, c.named)
		}
	}
}

// A range ends at a fix that is no release to move to. So a pin below it goes to the release
// that is there instead, never to the fix, and a pin at it or above it stays. To a reader that
// does not know where the range ends, as of v0.4.0, it ends at that release, or not at all:
// it too never raises a pin to the fix.
func TestRaise_FixWithdrawn(t *testing.T) {
	const above = "1.2.5"

	instead := vulnerable("1", osv.Npm, widget,
		osv.Event{Introduced: "0"}, osv.Event{Fixed: second}.FixedBy(third),
		osv.Event{Introduced: major}, osv.Event{Fixed: last})
	none := vulnerable("1", osv.Npm, widget,
		osv.Event{Introduced: "0"}, osv.Event{Fixed: second}.FixedBy(""))

	for name, c := range map[string]struct {
		known         *osv.Vulnerability
		from, to      string
		unaware       string
		held, stretch bool
	}{
		"below it":                {instead, first, third, third, false, false},
		"at it":                   {instead, second, second, third, false, false},
		"above it":                {instead, above, above, third, false, false},
		"in a later range":        {instead, major, last, last, false, false},
		"below it, with no other": {none, first, first, first, true, true},
		"above it, with no other": {none, above, above, above, false, true},
	} {
		contents := strings.Replace(pinned, first, c.from, 1)

		got, held := raise(t, contents, nil, c.known)
		if got != strings.Replace(pinned, first, c.to, 1) || (len(held) > 0) != c.held {
			t.Errorf("%s: raised to %q, holding %+v; want %s, held: %t", name, got, held, c.to, c.held)
		}

		unaware := *c.known
		unaware.Affected = slices.Clone(c.known.Affected)
		events := slices.Clone(unaware.Affected[0].Ranges[0].Events)

		for i := range events {
			events[i].Ends = ""
		}

		unaware.Affected[0].Ranges = []osv.Range{{Type: "SEMVER", Events: events}}

		got, held = raise(t, contents, nil, &unaware)
		if got != strings.Replace(pinned, first, c.unaware, 1) || (len(held) > 0) != c.stretch {
			t.Errorf("%s, by a reader of no end: raised to %q, holding %+v; want %s, held: %t",
				name, got, held, c.unaware, c.stretch)
		}
	}
}

// A pin that a rule keeps from its fix goes as far as it may, and is held with what still
// affects it there.
func TestRaise_Held(t *testing.T) {
	below := func(limit string) advisories.Keeps {
		return func(pin *advisories.Pin, version string) string {
			if pin.Name != widget || Compare(version, limit) >= 0 {
				return aRule
			}

			return ""
		}
	}

	known := []*osv.Vulnerability{
		vulnerable("1", osv.Npm, widget, since0(second)...),
		vulnerable("2", osv.Npm, widget, since0(major)...),
	}

	for limit, want := range map[string]struct {
		to   string
		left []string
	}{
		"1.0.1": {first, []string{"1", "2"}},
		major:   {second, []string{"2"}},
	} {
		got, held := raise(t, pinned, below(limit), known...)
		if got != strings.Replace(pinned, first, want.to, 1) {
			t.Errorf("below %s: raised to %q; want %s", limit, got, want.to)
		}

		if len(held) != 1 || held[0].Fix != major || held[0].Pin.Line != 1 ||
			held[0].Why != aRule || !slices.Equal(held[0].Vulnerabilities, want.left) {
			t.Errorf("below %s: held %+v; want 2.0.0 for %v", limit, held, want.left)
		}
	}
}

// A pin that a rule keeps from its fix is held with only what that would clear, apart from
// what no version fixes.
func TestRaise_HeldAndUnfixed(t *testing.T) {
	got, held := raise(t, pinned, func(*advisories.Pin, string) string { return aRule },
		vulnerable("1", osv.Npm, widget, since0()...),
		vulnerable("2", osv.Npm, widget, since0(second)...))

	if got != pinned || len(held) != 2 ||
		held[0].Fix != "" || !slices.Equal(held[0].Vulnerabilities, []string{"1"}) ||
		held[1].Fix != second || !slices.Equal(held[1].Vulnerabilities, []string{"2"}) {
		t.Errorf("raised to %q, holding %+v; want 1 with no fix, and 2 kept from %s",
			got, held, second)
	}
}

// A pin with a checksum stays, with a rule or without, and is held from its fix.
func TestRaise_Checksum(t *testing.T) {
	contents := strings.Replace(pinned, first, first+"@sha256:"+strings.Repeat("a", 64), 1)
	known := vulnerable("1", osv.Npm, widget, since0(second)...)

	for why, keeps := range map[string]advisories.Keeps{
		"the pin has the checksum of 1.0.0: write both": nil,
		aRule: func(*advisories.Pin, string) string { return aRule },
	} {
		got, held := raise(t, contents, keeps, known)
		if got != contents || len(held) != 1 || held[0].Fix != second || held[0].Why != why {
			t.Errorf("raised to %q, holding %+v; want it to stay, since %s", got, held, why)
		}
	}
}

// A pin that names a mirror is pinned and raised as the public package's when the update
// policy of its workspace says so, and is no pin of it otherwise.
func TestRaise_Mirrored(t *testing.T) {
	mirrored := strings.Replace(pinned, "/widget\n",
		"/widget?repository_url=https://npm.example.com/remote\n", 1)

	section, err := json.Marshal(Section{Vulnerabilities: []*osv.Vulnerability{
		vulnerable("1", osv.Npm, widget, since0(third)...),
	}})
	if err != nil {
		t.Fatal(err)
	}

	const mirrors = "registryAliases: {npm.example.com/remote: registry.npmjs.org}\n"

	for stated, want := range map[string]string{
		mirrors: strings.Replace(mirrored, first, third, 1), "": mirrored,
	} {
		source := tree.Files{file: mirrored, policy.File: stated}

		got, _, err := npm.RaiseWithin(t.Context(), section,
			&advisories.File{Name: file, Contents: mirrored, Tree: source}, nil)
		if err != nil || got != want {
			t.Errorf("raised to %q, %v by the policy %q; want %q", got, err, stated, want)
		}

		names, err := npm.Packages.Pinned(t.Context(), source)
		if err != nil || (len(names[widget]) == 1) != (stated != "") {
			t.Errorf("Pinned = %v, %v by the policy %q", names, err, stated)
		}
	}
}

// A value that is no version is an error that says where it is, never a pin to raise, and
// a version with a leading v, a prerelease or a build is one.
func TestRaise_NotAVersion(t *testing.T) {
	section, err := json.Marshal(Section{Vulnerabilities: []*osv.Vulnerability{}})
	if err != nil {
		t.Fatal(err)
	}

	for value, isOne := range map[string]bool{
		"latest": false, "^1.0.0": false, "1.0": false, "1": false,
		"v1.0.0": true, "1.0.0-rc.1": true, "1.0.0+build.5": true,
	} {
		_, _, err := npm.RaiseWithin(t.Context(), section, &advisories.File{
			Name: file, Contents: strings.Replace(pinned, first, value, 1),
		}, nil)

		switch {
		case isOne && err != nil:
			t.Errorf("%s: %v; want no error", value, err)
		case !isOne && (err == nil || !strings.Contains(err.Error(), "line 1: "+widget) ||
			!strings.Contains(err.Error(), value)):
			t.Errorf("%s: %v; want an error that names the line, the package and the value", value, err)
		}
	}
}

// A fix is the release that the advisory names, or the next good one of its major version
// when that was withdrawn, and none when the registry never had it.
func TestRelease(t *testing.T) {
	releases, _ := npm.Releases(t.Context(), widget)
	gone, serves := npm, npm
	serves.TakesWithdrawn = true

	for _, c := range []struct {
		of        *OSV
		fix, want string
	}{
		{&serves, first, first},
		{&serves, third, third},
		{&serves, second, third},
		{&serves, "1.1.0", ""},
		{&serves, last, last},
		{&gone, last, ""},
	} {
		if got, err := c.of.release(c.fix, releases); err != nil || got != c.want {
			t.Errorf("release of %s, taking withdrawn ones: %v = %q, %v; want %q",
				c.fix, c.of.TakesWithdrawn, got, err, c.want)
		}
	}
}

// The section has each vulnerability once, with its ranges of the pinned packages alone, and
// each fix a release to move to, where the range ends all the same. It has no range of commits,
// which no pin is in.
func TestTrimmed(t *testing.T) {
	both := vulnerable("1", osv.Npm, widget, since0("1.1.0", second)...)
	both.Affected[0].Ranges = append(both.Affected[0].Ranges,
		osv.Range{Type: commits, Events: since0("9305c0e12d43c4df999c3301a1f0c742264a657e")})
	both.Affected = append(both.Affected,
		vulnerable("1", osv.Npm, "other", since0("9.0.0")...).Affected...)

	found := map[osv.Package][]*osv.Vulnerability{
		{Ecosystem: osv.Npm, Name: widget}: {both, vulnerable("2", osv.CratesIO, widget)},
		{Ecosystem: osv.Npm, Name: "next"}: {both},
	}

	got, err := npm.trimmed(t.Context(), found, map[string][]string{widget: {"1.10.0", first}})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Vulnerabilities) != 1 || got.Modified != "2026-01-01" ||
		len(got.Vulnerabilities[0].Affected) != 1 ||
		len(got.Vulnerabilities[0].Affected[0].Ranges) != 1 ||
		!slices.Equal(got.Vulnerabilities[0].Affected[0].Ranges[0].Events, []osv.Event{
			{Introduced: "0"}, {Ends: "1.1.0"}, {Fixed: third, Ends: second},
		}) {
		t.Errorf("trimmed = %+v; want the one range of %s, with each end and 1.3.0 to move to",
			got, widget)
	}

	unread := npm
	unread.Releases = func(context.Context, string) ([]Release, error) {
		return nil, errors.ErrUnsupported
	}

	_, err = unread.trimmed(t.Context(), found, map[string][]string{widget: {first}})
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("trimmed with a registry that cannot be read = %v; want its error", err)
	}
}

// Every YAML and Go file with a pin of the ecosystem is read, and no TOML file.
func TestPinned(t *testing.T) {
	source := tree.Files{
		file: pinned, "b.toml": "widget = \"2.0.0\" # pin: pkg:npm/%40example/widget\n",
		"c.go":   "package c\n\nconst pin = \"1.2.0\" // pin: pkg:npm/%40example/widget\n",
		"d.yaml": "widget: 3.0.0 # pin: pkg:cargo/widget\n",
	}

	files, err := npm.Packages.Find(t.Context(), source)
	if want := []string{file, "c.go"}; err != nil || !slices.Equal(files, want) {
		t.Errorf("Find = %q, %v; want %q", files, err, want)
	}

	got, err := npm.Packages.Pinned(t.Context(), source)
	if want := []string{first, second}; err != nil || len(got) != 1 ||
		!slices.Equal(got[widget], want) {
		t.Errorf("Pinned = %v, %v; want %s at %q", got, err, widget, want)
	}
}

// answers is osv.dev with one vulnerability, of the package inner of crates.io.
type answers struct{ asked *string }

// RoundTrip answers the batch of queries r, whose body it keeps, or reads the record.
func (a answers) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"id": "A-1", "modified": "2026-01-01", "affected": [{
		"package": {"ecosystem": "crates.io", "name": "inner"},
		"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.2.0"}]}]}]}`

	if r.Method == http.MethodPost {
		sent, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err //nolint:wrapcheck // a test's transport
		}

		*a.asked = string(sent)
		body = `{"results": [{"vulns": [{"id": "A-1"}]}, {}]}`
	}

	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{}, Request: r,
		Body: io.NopCloser(strings.NewReader(body)),
	}, nil
}

// crates is crates.io with the crate tool, which locks inner, in 1.0.0 alone.
var crates = OSV{
	Ecosystem: osv.CratesIO,
	Packages:  func(*marker.Pin) (string, bool) { return "", false },
	Releases: func(context.Context, string) ([]Release, error) {
		return []Release{{Version: second}}, nil
	},
	Locks: func(_ context.Context, _ *http.Client, name, version string) (
		map[string][]string, bool, error,
	) {
		if name != tool {
			return nil, false, errors.ErrUnsupported
		}

		return map[string][]string{inner: {first}}, version == first, nil
	},
}

// The crate that crates has, and the one it locks.
const (
	tool  = "tool"
	inner = "inner"
)

// The section of a pinned version that locks others has their vulnerabilities and what it
// locks. One that publishes no lock is there with none, so it differs from one nobody read.
func TestFetchLocks(t *testing.T) {
	var asked string

	client := &http.Client{Transport: answers{&asked}}

	section, err := crates.Fetch(t.Context(), client, map[string][]string{tool: {first, second}})
	if err != nil {
		t.Fatal(err)
	}

	var got Section
	if err = json.Unmarshal(section, &got); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(asked, `"`+inner+`"`) || !strings.Contains(asked, `"`+tool+`"`) {
		t.Errorf("osv.dev was asked %s, want the pinned crate and the locked one", asked)
	}

	if len(got.Vulnerabilities) != 1 || got.Vulnerabilities[0].ID != "A-1" {
		t.Errorf("Vulnerabilities = %+v, want the locked crate's", got.Vulnerabilities)
	}

	want := map[string]map[string][]string{
		tool + "@" + first: {inner: {first}}, tool + "@" + second: nil,
	}
	if !reflect.DeepEqual(got.Locked, want) {
		t.Errorf("Locked = %v, want %v", got.Locked, want)
	}

	_, err = crates.Fetch(t.Context(), client, map[string][]string{"other": {first}})
	if !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), "other "+first) {
		t.Errorf("Fetch of a crate whose lock cannot be read = %v, want its error", err)
	}
}

// Brings names what the pinned versions of a section lock, each once.
func TestBrings(t *testing.T) {
	names, err := crates.Brings(json.RawMessage(
		`{"locked": {"a@1": {"syn": ["1"], "inner": ["1"]}, "b@1": {"syn": ["2"]}, "c@1": null}}`))
	if err != nil || !slices.Equal(names, []string{inner, "syn"}) {
		t.Errorf("Brings = %q, %v; want what each locks", names, err)
	}

	if _, err := crates.Brings(json.RawMessage("[")); err == nil {
		t.Error("Brings read what is no section")
	}
}

// A release that differs from the fix by its build alone is the fix, and takes the place of
// a withdrawn one. Of two that differ so, the one the registry names first is taken.
func TestRelease_Builds(t *testing.T) {
	releases := []Release{
		{Version: second + "+a", Withdrawn: true},
		{Version: second + "+b"},
		{Version: third + "+a"},
		{Version: third + "+b"},
	}

	if got, err := npm.release(second, releases); err != nil || got != second+"+b" {
		t.Errorf("release of %s = %q, %v; want its other build", second, got, err)
	}

	releases[1].Withdrawn = true

	if got, err := npm.release(second, releases); err != nil || got != third+"+a" {
		t.Errorf("release of %s = %q, %v; want the first build of %s", second, got, err, third)
	}
}

// A pin that no rule keeps goes to its fix. One that is kept from a version that clears no
// more than the one it may go to isn't held: nothing is lost.
func TestWithin(t *testing.T) {
	pin := marker.Pin{File: file, Line: 1, Version: first}
	fix := func(_, _ string, allowed func(string) bool) (string, []string, error) {
		if allowed(third) {
			return third, []string{"1"}, nil
		}

		return second, []string{"1"}, nil
	}

	to, held, err := within(&pin, widget, nil, fix)
	if err != nil || to != third || len(held) != 1 || held[0].Version != third {
		t.Errorf("within no rule = %s, %+v, %v; want %s, and 1 left there", to, held, err, third)
	}

	keeps := func(_ *advisories.Pin, version string) string {
		if version == third {
			return aRule
		}

		return ""
	}

	to, held, err = within(&pin, widget, keeps, fix)
	if err != nil || to != second || len(held) != 1 || held[0].Version != second ||
		held[0].Why != "" {
		t.Errorf("within a rule = %s, %+v, %v; want %s, and 1 left there", to, held, err, second)
	}
}
