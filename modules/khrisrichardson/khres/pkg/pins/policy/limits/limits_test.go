// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package limits_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy/limits"
)

const (
	name  = "tool-transform/versions"
	begin = "# BEGIN " + name + "\n"
	end   = "# END " + name + "\n"

	supported = ">=1.0.0 <2.0.0"
	untilDay  = "$now() < '2027-06-01'"

	every    = "  matchDepNames:\n  - pkg:github/**\n"
	anywhere = "- description: Anywhere.\n" + every + "  allowedVersions: \"*\"\n"
	hold     = "- description: Hold.\n" + every + "  allowedVersions: \"<1.5.0\"\n"
	ends     = "  matchJsonata:\n  - \"" + untilDay + "\"\n"
)

var region = limits.Region{Name: name, Beyond: "versions too new", Remedy: "ask"}

// pin returns the pin of the package called of.
func pin(of string) marker.Pin {
	purl := "pkg:github/example/" + of

	return marker.Pin{File: "tools.yaml", Line: 3, Written: purl, Purl: purl, Version: "v1.4.2"}
}

func read(t *testing.T, rules string) *policy.Policy {
	t.Helper()

	p, err := policy.Read("packageRules:\n" + rules)
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func TestNarrow(t *testing.T) {
	tool := pin("tool")

	for of, c := range map[string]struct {
		rules string
		want  []limits.Limit
	}{
		"no rule":       {"", []limits.Limit{{Allowed: "~1.4 " + supported}}},
		"any version":   {anywhere, []limits.Limit{{Allowed: supported}}},
		"the last rule": {anywhere + hold, []limits.Limit{{Allowed: "<1.5.0 " + supported}}},
		"until a day": {
			anywhere + hold + ends,
			[]limits.Limit{{Allowed: supported}, {Allowed: "<1.5.0 " + supported, Until: untilDay}},
		},
		"a rule after one until a day": {
			hold + ends + anywhere, []limits.Limit{{Allowed: supported}},
		},
		"either of two ranges": {
			strings.Replace(hold, "<1.5.0", ">1.1, <1.3||~1.5", 1),
			[]limits.Limit{{Allowed: ">1.1 <1.3 " + supported + " || ~1.5 " + supported}},
		},
		"a rule of another pin": {
			strings.Replace(anywhere, "**", "example/other", 1),
			[]limits.Limit{{Allowed: "~1.4 " + supported}},
		},
	} {
		t.Run(of, func(t *testing.T) {
			for i := range c.want {
				c.want[i].Pin = tool
			}

			got, err := limits.Narrow(read(t, c.rules), &tool, supported)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("Narrow = %+v, %v, want %+v", got, err, c.want)
			}
		})
	}

	branch := tool
	branch.Version = "main"

	if _, err := limits.Narrow(read(t, ""), &branch, supported); err == nil ||
		!strings.Contains(err.Error(), `tools.yaml:3: the pinned version "main" names no release`) {
		t.Errorf("Narrow of a branch = %v, want an error that names the pin", err)
	}
}

// group returns the limits of the pins of both tools, one of them until a day as well.
func group(*policy.Policy) ([]limits.Group, error) {
	return []limits.Group{{
		Description: "Why.", Files: "tools.*",
		Limits: []limits.Limit{
			{Pin: pin("other"), Allowed: "<1.5.0", Until: untilDay},
			{Pin: pin("tool"), Allowed: supported},
			{Pin: pin("other"), Allowed: supported},
			{Pin: pin("other"), Allowed: supported},
		},
	}}, nil
}

const written = `- description: Why.
  matchFileNames:
  - "tools.*"
  matchDepNames:
  - "pkg:github/example/other"
  - "pkg:github/example/tool"
  allowedVersions: ">=1.0.0 <2.0.0"
- description: Why.
  matchFileNames:
  - "tools.*"
  matchDepNames:
  - "pkg:github/example/other"
  matchJsonata:
  - "$now() < '2027-06-01'"
  allowedVersions: "<1.5.0"
`

func TestWrite(t *testing.T) {
	source := tree.Files{
		policy.File: "packageRules:\n" + anywhere + begin + "stale" + end + "# after\n",
	}

	edits, err := region.Write(t.Context(), source, group)
	if err != nil {
		t.Fatal(err)
	}

	want := "packageRules:\n" + anywhere + begin + written + end + "# after\n"
	if len(edits) != 1 || edits[0].Path != policy.File || edits[0].Contents != want {
		t.Fatalf("Write = %+v, want the policy\n%s", edits, want)
	}

	source[policy.File] = want
	if edits, err = region.Write(t.Context(), source, group); err != nil || len(edits) != 0 {
		t.Errorf("Write of a policy in step = %+v, %v, want nothing", edits, err)
	}

	edits, err = region.Write(t.Context(), source, nil)
	if err != nil || len(edits) != 1 ||
		edits[0].Contents != "packageRules:\n"+anywhere+begin+end+"# after\n" {
		t.Errorf("Write of nothing = %+v, %v, want the region emptied", edits, err)
	}

	for _, without := range []tree.Files{{}, {policy.File: "packageRules:\n" + anywhere}} {
		if edits, err = region.Write(t.Context(), without, nil); err != nil || len(edits) != 0 {
			t.Errorf("Write of nothing without a region = %+v, %v, want nothing", edits, err)
		}
	}
}

// A description that YAML would read as something else is quoted.
func TestWriteQuotes(t *testing.T) {
	for _, why := range []string{
		`It is "pkg:github/example/tool": 1.0`, "Two, # at most.", " A space.", "It's 1.0.",
	} {
		wrote(t, why)
	}
}

// wrote checks that a rule described as why reads back so.
func wrote(t *testing.T, why string) {
	t.Helper()

	edits, err := region.Write(t.Context(), tree.Files{
		policy.File: "packageRules:\n" + begin + end,
	}, func(earlier *policy.Policy) ([]limits.Group, error) {
		groups, err := group(earlier)
		groups[0].Description = why

		return groups, err
	})
	if err != nil {
		t.Fatal(err)
	}

	of := pin("tool")
	if got := read(t, strings.TrimPrefix(edits[0].Contents, "packageRules:\n")).
		For(&of).Description; got != why {
		t.Errorf("the description is %q, want %q", got, why)
	}
}

// A second region after the first may narrow what the first allows, and not widen it.
func TestWriteBeforeAnotherRegion(t *testing.T) {
	first := func(*policy.Policy) ([]limits.Group, error) {
		return []limits.Group{{Description: "Why.", Files: "tools.*", Limits: []limits.Limit{
			{Pin: pin("tool"), Allowed: "~1.4 || ~1.5"},
		}}}, nil
	}

	for later, ok := range map[string]bool{
		"~1.4 <1.4.9 || ~1.5 <1.4.9": true, "~1.4 || ~1.5": true, "~1.4 || ~1.50": false,
		"~1.4 <1.4.9": false, "<1.4.9": false, "~1.4 || ~1.5 || ~1.6": false,
	} {
		_, err := region.Write(t.Context(), tree.Files{
			policy.File: "packageRules:\n" + begin + end +
				strings.Replace(anywhere, `"*"`, `"`+later+`"`, 1),
		}, first)
		if (err == nil) != ok {
			t.Errorf("a later region that allows %s = %v, want accepted: %t", later, err, ok)
		}
	}
}

func TestWriteRefuses(t *testing.T) {
	const absent = "has no region"

	errGroups := errors.New("no groups")

	for of, c := range map[string]struct {
		contents string
		groups   func(*policy.Policy) ([]limits.Group, error)
		want     string
	}{
		"no policy":  {"", group, absent},
		"no region":  {"packageRules:\n" + anywhere, group, absent},
		"no end":     {"packageRules:\n" + begin, group, absent},
		"bad before": {"packageRules: 1\n" + begin + end, group, "before the region " + name},
		"bad after":  {"packageRules:\n" + begin + end + "other: 1\n", group, policy.File + ": "},
		"no groups": {
			"packageRules:\n" + begin + end,
			func(*policy.Policy) ([]limits.Group, error) { return nil, errGroups }, "no groups",
		},
		"two groups of one pin": {
			"packageRules:\n" + begin + end,
			func(earlier *policy.Policy) ([]limits.Group, error) {
				groups, err := group(earlier)

				return append(groups, limits.Group{
					Description: "Why else.", Files: "*.yaml",
					Limits: []limits.Limit{{Pin: pin("tool"), Allowed: "<1.5.0"}},
				}), err
			},
			"lets pkg:github/example/tool move",
		},
		"a later rule": {
			"packageRules:\n" + begin + end + anywhere, group,
			"tools.yaml:3: a rule after the region " + name + " of " + policy.File +
				" lets pkg:github/example/tool move to versions too new: move that rule before the " +
				"region, or ask",
		},
		"a later rule until another day": {
			"packageRules:\n" + begin + end + strings.Replace(anywhere, `"*"`, `"`+supported+`"`, 1) +
				strings.Replace(ends, "06-01", "07-01", 1),
			group, "a rule after the region",
		},
		"a later rule until a day": {
			"packageRules:\n" + begin + end + hold + ends, group, "a rule after the region",
		},
	} {
		t.Run(of, func(t *testing.T) {
			_, err := region.Write(t.Context(), tree.Files{policy.File: c.contents}, c.groups)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Write = %v, want an error with %q", err, c.want)
			}
		})
	}
}
