// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
)

// A malicious release fails the check of a lock, whatever its record says of versions, and so
// does one that a record names alone. A vulnerability that no version fixes is only noted, but
// for an accepted one, and one that a later version fixes fails.
func TestStandings(t *testing.T) {
	const (
		since = `{"introduced": "0"}`
		all   = `"ranges": [{"type": "SEMVER", "events": [` + since + `]}]`
		last  = `"ranges": [{"type": "SEMVER", "events": [` + since +
			`, {"last_affected": "` + oldVersion + `"}]}]`
		later = `"ranges": [{"type": "SEMVER", "events": [` + since + `, {"fixed": "1.0.10"}]}]`
		above = `"ranges": [{"type": "SEMVER", "events": [{"introduced": "1.0.5"}, ` +
			`{"fixed": "1.0.10"}]}]`
		back = `"ranges": [{"type": "SEMVER", "events": [` + since +
			`, {"fixed": "0.9.0"}, {"introduced": "0.9.5"}]}]`
		named = `"versions": ["` + oldVersion + `"]`
		bad   = "MAL-0000-0001"
	)

	for name, tc := range map[string]struct {
		id, affected, rule string
	}{
		"malicious, every version":         {bad, all, ruleLockRefused},
		"malicious, by its version":        {bad, named, ruleLockRefused},
		"malicious, with a later one":      {bad, later, ruleLockRefused},
		"named by its version alone":       {npmID, named, ruleLockRefused},
		"named, and fixed":                 {npmID, named + ", " + above, ruleLockFixed},
		"fixed by a later one":             {npmID, later, ruleLockFixed},
		"no fix":                           {npmID, all, ""},
		"fixed below, and back since":      {npmID, back, ""},
		"no fix, with a last one affected": {npmID, last, ""},
	} {
		record := func(ecosystem, of string) string {
			return `{"vulnerabilities": [{"id": "` + tc.id + `", "affected": [` +
				`{"package": {"ecosystem": "` + ecosystem + `", "name": "` + of + `"}, ` + tc.affected + `}]}]`
		}

		workspace := lockedWorkspace()
		workspace[advisories.Recording] = `{
"asked": {"cargo": ["gadget", "sprocket"], "npm": ["tool", "widget"]},
"cargo": ` + record("crates.io", lockedCrate) + `,
  "locked": {"gadget@1.0.0": {"sprocket": ["1.0.0"]}}},
"npm": ` + record("npm", lockedNpm) + `}}`

		npm, err := npmFindings(t.Context(), workspace)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		_, crates, err := pinnedCrateFindings(t.Context(), workspace)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		stands(t, name, tc.rule, npm, &accepted{Npm: lockedTool, IDs: []string{tc.id}, Reason: why})
		stands(t, name, tc.rule, crates, &accepted{Crate: pinnedTool, IDs: []string{tc.id}, Reason: why})
	}
}

// stands fails t unless judged has one finding of rule, or one note when that is "", which names
// what acc accepts, and neither with acc.
func stands(t *testing.T, name, rule string, judged *judgedLocks, acc *accepted) {
	t.Helper()

	kind, owner := acc.lockOwner()

	results, noted := judged.verdict(kind, nil, "move"), judged.unfixed(kind, nil)
	said := make([]string, 0, len(results)+len(noted))
	rules := make([]string, 0, len(results)+len(noted))

	for _, found := range results {
		said, rules = append(said, found.message), append(rules, found.rule)
	}

	for _, n := range noted {
		said, rules = append(said, n.text), append(rules, "")
	}

	if !slices.Equal(rules, []string{rule}) || !strings.Contains(said[0], acc.IDs[0]) ||
		!strings.Contains(said[0], string(kind)+" "+owner+" locks") {
		t.Errorf("%s, %s: it says %q by %q, want one by %q", name, kind, said, rules, rule)
	}

	// One of another vulnerability, owner or kind accepts nothing here.
	others := []accepted{
		{Npm: acc.Npm, Crate: acc.Crate, IDs: []string{"GHSA-0000-0000-0002"}, Reason: why},
		{Npm: lockedNpm, IDs: acc.IDs, Reason: why},
		{Crate: lockedCrate, IDs: acc.IDs, Reason: why},
		{Npm: acc.Crate, Crate: acc.Npm, IDs: acc.IDs, Reason: why},
	}
	if got := judged.unfixed(kind, others); len(got) != len(noted) {
		t.Errorf("%s, %s: with others accepted, it noted %+v", name, kind, got)
	}

	accepting := []accepted{*acc}
	results, noted = judged.verdict(kind, accepting, "move"), judged.unfixed(kind, accepting)

	if len(results) != 0 || len(noted) != 0 {
		t.Errorf("%s, %s: accepted, it found %+v and noted %+v", name, kind, results, noted)
	}
}
