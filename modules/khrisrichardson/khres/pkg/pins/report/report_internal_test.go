// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package report

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

const (
	purl      = "pkg:github/o/tool"
	was, next = "v1.0.0", "v1.1.0"
	tooYoung  = "too young"
	published = "2026-12-22T01:02:03Z"
	// useB is what a publisher says of a package it gave up.
	useB      = "use b"
	flaw      = "GO-1"
	patchOnly = "patches"
)

var (
	commit = strings.Repeat("a", 40)
	digest = strings.Repeat("b", 64)
)

// tagged returns a pin of purl's tag version and its commit.
func tagged(version string) marker.Pin {
	return marker.Pin{
		File: "env.yaml", Purl: purl, Version: version, Algorithm: "sha1", Digest: commit,
	}
}

// entriesOf returns the entries of the report of found.
func entriesOf(t *testing.T, found ...Found) []dependency {
	t.Helper()

	text, err := Write(found, nil)
	if err != nil {
		t.Fatal(err)
	}

	var d document
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		t.Fatal(err)
	}

	return d.Repositories[repository].PackageFiles[manager][0].Deps
}

// Each state is told by the fields Renovate tells it by, and the zero one, or one
// this package does not know, is a warning and never a pin with nothing newer.
func TestWriteStates(t *testing.T) {
	base := dependency{
		DepName: purl, CurrentValue: was, CurrentDigest: commit, CurrentVersion: was,
		Updates: []update{}, Warnings: []warning{},
	}

	with := func(change func(*dependency)) dependency {
		d := base
		change(&d)

		return d
	}
	unread := func(message string) dependency {
		return with(func(d *dependency) {
			d.CurrentVersion, d.Warnings = "", []warning{{Topic: purl, Message: message}}
		})
	}

	for name, c := range map[string]struct {
		found Found
		want  dependency
	}{
		"unreadable":       {Found{Why: "refused"}, unread("refused")},
		"nothing said":     {Found{}, unread("nothing says why")},
		"an unknown state": {Found{State: Skipped + 1, Why: "?"}, unread("?")},
		"current":          {Found{State: Current}, base},
		"withdrawn": {
			Found{State: Current, Withdrawn: useB},
			with(func(d *dependency) { d.Deprecation = useB }),
		},
		"follows": {
			Found{State: Follows},
			with(func(d *dependency) { d.SkipReason = "disabled" }),
		},
		"skipped": {
			Found{State: Skipped, Why: "a script moves it"},
			with(func(d *dependency) { d.SkipReason = "disabled" }),
		},
		"moves": {
			Found{State: Moves, To: tagged(next), Newer: "v1.2.0", Fixes: true, Why: flaw},
			with(func(d *dependency) {
				d.Updates = []update{{
					NewValue: next, NewDigest: commit, PendingVersions: []string{"v1.2.0"},
					IsVulnerabilityAlert: true, PrBodyNotes: []string{flaw},
				}}
			}),
		},
		"moves, and waits for a newer version": {
			Found{State: Moves, To: tagged(next), Waits: &Waits{To: tagged("v2.0.0"), Why: patchOnly}},
			with(func(d *dependency) {
				d.Updates = []update{{NewValue: next, NewDigest: commit}, {
					NewValue: "v2.0.0", NewDigest: commit, PendingChecks: true,
					PrBodyNotes: []string{patchOnly},
				}}
			}),
		},
		"moves, with older versions to fall back on": {
			Found{State: Moves, To: tagged(next), Older: []marker.Pin{tagged("v1.0.1")}},
			with(func(d *dependency) {
				d.Updates = []update{
					{NewValue: "v1.0.1", NewDigest: commit}, {NewValue: next, NewDigest: commit},
				}
			}),
		},
		"held": {
			Found{
				State: Held, To: marker.Pin{Version: next, Algorithm: "sha1"}, Published: published,
				Why: tooYoung,
			},
			with(func(d *dependency) {
				d.Updates = []update{{
					NewValue: next, ReleaseTimestamp: published, PendingChecks: true,
					PrBodyNotes: []string{tooYoung},
				}}
			}),
		},
	} {
		t.Run(name, func(t *testing.T) {
			c.found.Pin = tagged(was)

			if got := entriesOf(t, c.found); !reflect.DeepEqual(got, []dependency{c.want}) {
				t.Errorf("Write = %+v\nwant %+v", got, c.want)
			}
		})
	}
}

// A digest is written with its algorithm, and a file's purl names it at its version.
func TestWriteFile(t *testing.T) {
	pin := marker.Pin{
		Purl: purl + "?file_name=tool-%2A.zip", Version: was, Algorithm: "sha256", Digest: digest,
	}

	got := entriesOf(t, Found{Pin: pin, State: Current})
	if len(got) != 1 || got[0].CurrentDigest != "sha256:"+digest ||
		!strings.Contains(got[0].DepName, "tool-"+was+".zip") {
		t.Errorf("Write = %+v", got)
	}
}

// Pins of one package at one version are an entry once when the lookup says the
// same of each, and an entry for each file that holds one when it does not, so
// neither finding hides the other.
func TestWriteOnce(t *testing.T) {
	const second, third = "b/env.yaml", "c/env.yaml"

	at := func(file, version string, state State) Found {
		f := Found{Pin: tagged(version), State: state, To: tagged(next)}
		f.Pin.File = file

		return f
	}

	first := tagged(was).File

	for name, c := range map[string]struct {
		found []Found
		files []string
	}{
		"the same": {[]Found{at(first, was, Current), at(second, was, Current)}, []string{""}},
		"one that differs": {
			[]Found{
				at(first, was, Current), at(first, was, Current), at(second, was, Moves),
				at(third, was, Current),
			},
			[]string{first, second, third},
		},
		"one that differs in a file": {
			[]Found{at(first, was, Current), at(first, was, Moves)}, []string{first, first},
		},
		"another version": {
			[]Found{at(first, was, Current), at(second, next, Held)}, []string{"", ""},
		},
	} {
		deps := entriesOf(t, c.found...)
		files := make([]string, len(deps))

		for i := range deps {
			files[i] = deps[i].DepType
		}

		if !slices.Equal(files, c.files) {
			t.Errorf("%s: entries of the files %q; want %q", name, files, c.files)
		}
	}
}

func TestWriteProblems(t *testing.T) {
	text, err := Write(nil, []string{"npm: exit code 1"})
	if err != nil || !strings.Contains(text, `"msg": "npm: exit code 1"`) {
		t.Errorf("Write = %s, %v; want the problem", text, err)
	}
}

func TestUnread(t *testing.T) {
	down := Found{Pin: tagged(was), Why: "down"}

	got := Unread([]Found{{Pin: tagged(next), State: Current}, down, down})
	if want := []string{purl + " at " + was + ": down"}; !slices.Equal(got, want) {
		t.Errorf("Unread = %q; want %q", got, want)
	}
}

// TestWriteRequirements checks that each go.mod has its own entries, by module path, and
// that a replaced requirement is skipped.
func TestWriteRequirements(t *testing.T) {
	const module, local = "example.com/Tool", "example.com/local"

	of := func(file, version string) Found {
		return Found{State: Current, Pin: marker.Pin{File: file, Purl: "pkg:golang/x", Version: version}}
	}
	moves := of("a/go.mod", "v1.0.0")
	moves.State, moves.To = Moves, marker.Pin{Version: "v1.1.0"}

	text, err := WriteRequirements([]Requirement{
		{Found: moves, Module: module},
		{Found: of("a/go.mod", "v0.0.0"), Module: local, Replaced: true},
		{Found: of("b/go.mod", "v1.1.0"), Module: module},
	}, []string{"wrong"})
	if err != nil {
		t.Fatal(err)
	}

	var got document
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}

	entry := func(name, version string) dependency {
		return dependency{
			DepName: name, DepType: "require", CurrentValue: version, CurrentVersion: version,
			Updates: []update{}, Warnings: []warning{},
		}
	}
	first, second := entry(module, "v1.0.0"), entry(local, "v0.0.0")
	first.Updates = []update{{NewValue: "v1.1.0"}}
	second.SkipReason = "local-dependency"

	want := map[string][]packageFile{"gomod": {
		{PackageFile: "a/go.mod", Deps: []dependency{first, second}},
		{PackageFile: "b/go.mod", Deps: []dependency{entry(module, "v1.1.0")}},
	}}
	if !reflect.DeepEqual(got.Repositories["local"].PackageFiles, want) ||
		len(got.Problems) != 1 {
		t.Errorf("report = %s", text)
	}
}
