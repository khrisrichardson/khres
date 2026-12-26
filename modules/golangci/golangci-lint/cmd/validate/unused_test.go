// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// The configuration of a module is the one in the nearest directory at or
// above its own.
func TestGoverning(t *testing.T) {
	configs := []string{rootConfig, "a/b/" + tomlName}

	for dir, want := range map[string]string{
		".": configs[0], "a": configs[0], "a/bc": configs[0], "a/b": configs[1], "a/b/c/d": configs[1],
	} {
		if got := governing(dir, configs); got != want {
			t.Errorf("%s: got %s, want %s", dir, got, want)
		}
	}

	if got := governing("a", configs[1:]); got != "" {
		t.Errorf("a module below no configuration: got %s, want none", got)
	}
}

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
