// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// A package that does not compile fails the count, and a finding does not.
func TestCompiled(t *testing.T) {
	for _, report := range []string{noIssues, anIssue} {
		if err := compiled(report); err != nil {
			t.Error(err)
		}
	}

	for _, report := range []string{strings.ReplaceAll(anIssue, errcheck, typecheck), "not sarif"} {
		if compiled(report) == nil {
			t.Errorf("%s: no error", report)
		}
	}
}

// The report says how much it covers, and what it leaves out.
func TestCountString(t *testing.T) {
	stale := exclusion{Path: "a", Text: "b", line: 7}
	unplaced := exclusion{Path: "c", Text: "d"}

	for _, c := range []struct {
		name  string
		count count
		want  string
	}{
		{
			"every module",
			count{
				config: "x/.golangci.yml", modules: []string{"x", "x/y"}, governed: 2,
				exclusions: []exclusion{stale, unplaced, unplaced}, unused: []exclusion{stale, unplaced},
			},
			"x/.golangci.yml: 2 of 3 exclusions suppress nothing, counted in 2 of its 2 Go modules\n" +
				"x/.golangci.yml:7: Text: \"b\", Path: \"a\"\n" +
				"x/.golangci.yml: Text: \"d\", Path: \"c\"\n",
		},
		{
			"some modules",
			count{
				config: rootConfig, modules: []string{"x"}, governed: 2, uncounted: 3,
				exclusions: []exclusion{stale},
			},
			".golangci.yml: 0 of 1 exclusions suppress nothing, counted in 1 of its 2 Go modules\n" +
				"  a module left out may still use them\n" +
				"  not counted: 3 entries that exclude by path alone\n",
		},
		{
			"no module",
			count{config: rootConfig, governed: 2},
			".golangci.yml: not counted, since it governs none of the Go modules\n",
		},
	} {
		if diff := cmp.Diff(c.want, c.count.String()); diff != "" {
			t.Errorf("%s (-want +got):\n%s", c.name, diff)
		}
	}
}

// TestReportOf checks that an exclusion that suppresses nothing is an error, by its line,
// only for a caller that refuses one.
func TestReportOf(t *testing.T) {
	stale := exclusion{Path: "a", Text: "b", line: 7}
	used := count{
		config: rootConfig, modules: []string{"x"}, governed: 1, exclusions: []exclusion{stale},
	}
	unused := used
	unused.unused = []exclusion{stale}

	for _, c := range []struct {
		name    string
		counts  []count
		refuse  bool
		refused bool
	}{
		{"all used", []count{used}, true, false},
		{"one unused, listed", []count{used, unused}, false, false},
		{"one unused, refused", []count{used, unused}, true, true},
	} {
		report, err := reportOf(c.counts, c.refuse)
		if (err != nil) != c.refused || (report == "") != c.refused {
			t.Errorf("%s: reportOf = %q, %v; want an error %t", c.name, report, err, c.refused)
		}

		if err != nil && !strings.Contains(err.Error(), rootConfig+":7: ") {
			t.Errorf("%s: %v doesn't say where", c.name, err)
		}
	}
}
