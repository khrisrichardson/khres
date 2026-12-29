// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// A pin is in the group that the policy's rules of the day name, and the settings say of
// which groups the pins are to be at one version.
func TestGroups(t *testing.T) {
	const family, passing = "family", "passing"

	source := tree.Files{File: "packageRules:\n" +
		"- {description: a, matchDepNames: [pkg:npm/a], groupName: " + family + "}\n" +
		"- {description: b, matchDepNames: [pkg:npm/b], groupName: " + passing +
		", matchJsonata: [\"$now() < '2027-01-01'\"]}\n"}
	after := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	before := after.AddDate(0, 0, -1)

	for day, want := range map[time.Time]string{before: passing, after: ""} {
		group, one, err := Groups(t.Context(), source, day, []string{family}, []string{passing})
		if err != nil {
			t.Fatal(err)
		}

		if !maps.Equal(one, map[string]bool{family: true, passing: false}) {
			t.Errorf("at one version: %v", one)
		}

		of := func(purl string) string { return group([]marker.Pin{{Purl: purl}}) }
		if of("pkg:npm/a") != family || of("pkg:npm/b") != want || of("pkg:npm/c") != "" {
			t.Errorf("on %s: groups %q, %q and %q", day, of("pkg:npm/a"), of("pkg:npm/b"), of("pkg:npm/c"))
		}
	}

	for name, lists := range map[string][2][]string{
		"no rule of":   {{"famliy"}, nil},
		"need not be":  {{family}, {family}},
		`groupName "x`: {nil, {"x"}},
	} {
		if _, _, err := Groups(t.Context(), source, before, lists[0], lists[1]); err == nil ||
			!strings.Contains(err.Error(), name) {
			t.Errorf("Groups of %v = %v, want an error that says %q", lists, err, name)
		}
	}
}
