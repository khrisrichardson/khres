// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"
)

// stream is what govulncheck -format json prints for a binary: a vulnerability it
// reaches with a tagged fix, one fixed only in a pseudo-version, and one only imported.
const stream = `{"config":{"protocol_version":"v1.0.0"}}
{"osv":{"id":"GO-1"}}
{"finding":{"osv":"GO-1","fixed_version":"v1.20.2","trace":[{"module":"m","function":"F"}]}}
` + `{"finding":{"osv":"GO-2","fixed_version":"v0.58.1-0.20261009181718-2f1f834330b2",` +
	`"trace":[{"module":"x","function":"G"}]}}
{"finding":{"osv":"GO-3","fixed_version":"v1.0.1","trace":[{"module":"y","package":"y"}]}}
{"finding":{"osv":"GO-4","fixed_version":"go1.27.4","trace":[{"module":"stdlib","function":"Get"}]}}
`

func TestFindings(t *testing.T) {
	got, err := findings(tool, strings.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}

	want := []finding{
		{binary: tool, id: go1, fixed: true},
		{binary: tool, id: go2},
		{binary: tool, id: go4, fixed: true},
	}
	if len(got) != len(want) {
		t.Fatalf("findings = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("findings[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// unnamedStream is what govulncheck prints for a binary with no symbols of a module m with
// two advisories: one names no package, and the other names one.
const unnamedStream = `{"config":{"protocol_version":"v1.0.0"}}
{"osv":{"id":"GO-1","affected":[{"package":{"name":"m"},"ecosystem_specific":{}}]}}
{"osv":{"id":"GO-2","affected":[{"package":{"name":"m"},` +
	`"ecosystem_specific":{"imports":[{"path":"m/p"}]}}]}}
{"finding":{"osv":"GO-1","fixed_version":"v1.20.2","trace":[{"module":"m"}]}}
{"finding":{"osv":"GO-2","fixed_version":"v1.20.2","trace":[{"module":"m"}]}}
`

// What a binary may reach fails as what it reaches does, and the message tells them apart.
func TestFindingsUnknown(t *testing.T) {
	got, err := findings(tool, strings.NewReader(unnamedStream))
	if err != nil {
		t.Fatal(err)
	}

	want := finding{binary: tool, id: go1, fixed: true, unknown: true}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("findings = %+v, want only %+v", got, want)
	}

	said := described(reached(got, nil))
	if said == nil || !strings.Contains(said.Error(), "may reach "+go1) ||
		!strings.Contains(said.Error(), ruleBinaryFixed) {
		t.Errorf("verdict = %v, want that the binary may reach %s", said, go1)
	}

	accepting := []accepted{{Binary: tool, ID: go1, Reason: why}}
	if stale := outlived(got, accepting); len(stale) != 0 {
		t.Errorf("outlived = %+v, want a statement of what a binary may reach kept", stale)
	}

	known := strings.NewReader(unnamedStream +
		`{"finding":{"osv":"GO-1","trace":[{"module":"m","function":"F"}]}}`)
	if got, err := findings(tool, known); err != nil || len(got) != 1 || got[0].unknown {
		t.Errorf("findings = %+v, %v, want one that the binary is known to reach", got, err)
	}
}

// Each package's check judges what its binaries reach, and accepted-binaries the
// statements, over what all of them reach.
func TestVerdict(t *testing.T) {
	fixable := finding{binary: tool, id: go1, fixed: true}
	unfixed := finding{binary: tool, id: go2}

	tests := map[string]struct {
		found []finding
		acc   []accepted
		want  []string
	}{
		"nothing reached": {},
		"unfixed accepted": {
			found: []finding{unfixed}, acc: []accepted{{Binary: tool, ID: go2, Reason: why}},
		},
		// A crate's entry is Crates', not a binary's that no longer reaches it.
		"crate entry": {acc: aboutBinaries(
			[]accepted{{Crate: tool, IDs: []string{go9}, Reason: why}})},
		"unfixed unlisted": {
			found: []finding{unfixed},
			want:  []string{"pkg:generic/tool: " + ruleBinaryUnaccepted, "accept it"},
		},
		"fixable": {
			found: []finding{fixable},
			want:  []string{"pkg:generic/tool: " + ruleBinaryFixed, "tagged release fixes"},
		},
		"fixable accepted": {
			found: []finding{fixable}, acc: []accepted{{Binary: tool, ID: go1, Reason: why}},
			want: []string{"now fixes it"},
		},
		"stale entry": {
			acc:  []accepted{{Binary: tool, ID: go9, Reason: why, File: "vex.json"}},
			want: []string{"vex.json: " + ruleAcceptanceOutlives, "no longer reaches"},
		},
		"empty reason": {
			found: []finding{unfixed}, acc: []accepted{{Binary: tool, ID: go2, Reason: " "}},
			want: []string{ruleAcceptanceUnreasoned, "no reason"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := described(append(reached(tt.found, tt.acc), outlived(tt.found, tt.acc)...))
			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("verdict = %v, want nil", err)
				}

				return
			}

			for _, w := range tt.want {
				if err == nil || !strings.Contains(err.Error(), w) {
					t.Errorf("verdict = %v, want it to mention %q", err, w)
				}
			}
		})
	}
}

// A package's check leaves a statement its own binaries do not need to
// accepted-binaries, since another package's may.
func TestReachedLeavesStatements(t *testing.T) {
	acc := []accepted{{Binary: "other", ID: go9, Reason: " ", File: "vex.json"}}

	if got := reached(nil, acc); len(got) != 0 {
		t.Errorf("reached = %+v, want nothing of another binary's statement", got)
	}
}

// PrebuiltPackage holds its own pins alone, so a pin that moves elsewhere
// leaves it as it was, and refuses a key that names none.
func TestPrebuiltPackage(t *testing.T) {
	const git = "pkg:apk/wolfi/git"

	all := &PrebuiltPackages{
		Pins:       `{"` + git + `":["git=2.1-r0"],"pkg:apk/wolfi/bash":["bash=5.3-r0"]}`,
		Statements: "[]",
	}

	got, err := all.PrebuiltPackage(git)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got.Pinned, []string{"git=2.1-r0"}) {
		t.Errorf("%s pins %q, want its own version alone", git, got.Pinned)
	}

	if _, err := all.PrebuiltPackage("pkg:apk/wolfi/none"); err == nil {
		t.Error("PrebuiltPackage of a package nothing pins gave no error")
	}
}

func TestPinnedName(t *testing.T) {
	for pin, want := range map[string]string{
		"git=2.1-r0":                         "pkg:apk/wolfi/git@2.1-r0",
		"https://example.com/a.zip@sha256:1": "https://example.com/a.zip",
	} {
		if got := pinnedName(pin); got != want {
			t.Errorf("pinnedName(%q) = %q, want %q", pin, got, want)
		}
	}
}

func TestPackageFiles(t *testing.T) {
	db := "P:busybox\nV:1.37.0-r50\nF:bin\nR:busybox\n\n" +
		"P:cosign-3\nV:3.1.6-r0\nF:usr\nF:usr/bin\nR:cosign\n\n"

	got, err := packageFiles(db, "cosign-3")
	if err != nil || len(got) != 1 || got[0] != "usr/bin/cosign" {
		t.Errorf("packageFiles = %q, %v; want the package's one file", got, err)
	}

	if _, err := packageFiles(db, "git"); err == nil {
		t.Error("packageFiles listed a package the database does not hold")
	}
}

func TestSections(t *testing.T) {
	out := "### a\n" + stream + "### b\n" + `{"config":{"protocol_version":"v1.0.0"}}` + "\n" +
		`{"finding":{"osv":"GO-9","trace":[{"function":"F"}]}}` + "\n"

	names, got, err := sections(out)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(names, []string{"a", "b"}) {
		t.Errorf("sections scanned %q, want a and b", names)
	}

	if len(got) != 4 || got[0].binary != "a" || got[3] != (finding{binary: "b", id: go9}) {
		t.Errorf("sections = %+v", got)
	}

	fixed := finding{binary: "b", id: go9, fixed: true}
	if d := dedupe(append(got, fixed)); d[len(d)-1] != fixed {
		t.Errorf("dedupe = %+v, want GO-9 fixed once any copy is", d)
	}
}

// acceptedTable gives a binary's entry one row per vulnerability, and a
// crate's one row whose IDs are folded under their count.
func TestAcceptedTable(t *testing.T) {
	got := acceptedTable([]accepted{
		{Binary: tool, ID: go1, Reason: why},
		{Crate: taplo, IDs: []string{"RUSTSEC-1", "RUSTSEC-2"}, Reason: "multi\n line"},
	})
	for _, want := range []string{
		"| binary `tool` | [GO-1](https://pkg.go.dev/vuln/GO-1) | why |",
		"| crate `taplo-cli` | <details><summary>2 vulnerabilities</summary>" +
			"[RUSTSEC-1](https://osv.dev/vulnerability/RUSTSEC-1) " +
			"[RUSTSEC-2](https://osv.dev/vulnerability/RUSTSEC-2)</details> | multi line |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("acceptedTable =\n%s\nwant a row %q", got, want)
		}
	}

	if !strings.Contains(acceptedTable(nil), "| none | | |") {
		t.Error("acceptedTable(nil) has no none row")
	}
}

// A package pinned at two versions has a result for each that reaches a
// vulnerability, naming that version.
func TestReachedNamesEachPin(t *testing.T) {
	const older, newer = "tool=1.0.0-r0", "tool=2.0.0-r0"

	found := dedupe([]finding{
		{binary: tool, id: go1, fixed: true, pin: older},
		{binary: tool, id: go1, fixed: true, pin: newer},
		{binary: tool, id: go2, fixed: true, pin: older},
	})

	err := described(reached(found, nil))
	for _, want := range []string{
		"tool, from " + older + ", reaches GO-1", "tool, from " + newer + ", reaches GO-1",
		"tool, from " + older + ", reaches GO-2",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("reached = %v, want %q", err, want)
		}
	}

	if len(found) != 3 {
		t.Errorf("dedupe = %+v, want one finding per pin and vulnerability", found)
	}
}
