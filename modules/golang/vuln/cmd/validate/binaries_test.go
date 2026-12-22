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

	want := []finding{{tool, go1, true}, {tool, go2, false}, {tool, "GO-4", true}}
	if len(got) != len(want) {
		t.Fatalf("findings = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("findings[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestVerdict(t *testing.T) {
	fixable := finding{tool, go1, true}
	unfixed := finding{tool, go2, false}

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
		"crate entry": {acc: []accepted{{Crate: tool, IDs: []string{go9}, Reason: why}}},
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
			err := described(verdict(tt.found, tt.acc, nil))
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
	out := "### a\n" + stream + "### b\n" + `{"config":{}}` + "\n" +
		`{"finding":{"osv":"GO-9","trace":[{"function":"F"}]}}` + "\n"

	names, got, err := sections(out)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(names, []string{"a", "b"}) {
		t.Errorf("sections scanned %q, want a and b", names)
	}

	if len(got) != 4 || got[0].binary != "a" || got[3] != (finding{"b", go9, false}) {
		t.Errorf("sections = %+v", got)
	}

	fixed := finding{"b", go9, true}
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

// A binary's result names the pin it came from.
func TestVerdictNamesThePin(t *testing.T) {
	found := []finding{{binary: tool, id: go1, fixed: true}}

	err := described(verdict(found, nil, map[string]string{tool: "tool=1.0.0-r0"}))
	if err == nil || !strings.Contains(err.Error(), "tool, from tool=1.0.0-r0, reaches GO-1") {
		t.Errorf("verdict = %v, want it to name the pin", err)
	}
}
