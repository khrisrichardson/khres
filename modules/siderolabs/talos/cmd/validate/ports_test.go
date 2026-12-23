// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/port"
)

// portFile is the port the tests plant, and reviewed the release its mark
// names.
const (
	portFile = "modules/a/verify.go"
	reviewed = "v1.14.7"
)

// The ports are what the check examined; each finding is a result of its own
// rule at its port; no port examined nothing, which could not run.
func TestJudge(t *testing.T) {
	p := port.Port{File: portFile, Reviewed: reviewed, Sources: []string{"verify.go"}}
	found := []finding{portBehind(p, "v1.15.0", "diff"), markMissing(p, "verify.go")}

	for _, c := range []struct {
		name     string
		examined []string
		found    []finding
		want     outcome.Outcome
	}{
		{"clean", []string{portFile}, nil, outcome.Clean},
		{"findings", []string{portFile}, found, outcome.Findings},
		{"no port", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("talos-validate ports", "v0.0.0")
			outcome.Reported(run, outcome.KindFile, c.examined...)
			judge(run, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			rules := make([]string, 0, len(run.Results))
			for _, r := range run.Results {
				rules = append(rules, *r.RuleID)

				if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != portFile {
					t.Errorf("result at %s, want %s", uri, portFile)
				}
			}

			want := make([]string, 0, len(c.found))
			for _, f := range c.found {
				want = append(want, f.rule)
			}

			if !slices.Equal(rules, want) {
				t.Errorf("rules = %v, want %v", rules, want)
			}
		})
	}
}

// A port compared with the release the pins name is up to date, without a
// look at Talos.
func TestUnchangedAtReviewed(t *testing.T) {
	p := port.Port{File: portFile, Reviewed: reviewed, Sources: []string{"verify.go"}}

	found, err := unchanged(t.Context(), p, reviewed)
	if err != nil || len(found) != 0 {
		t.Errorf("unchanged() = %v, %v; want nothing", found, err)
	}
}

// A port's findings name the releases and what to do.
func TestFindingMessages(t *testing.T) {
	p := port.Port{File: portFile, Reviewed: reviewed}

	if m := portBehind(p, "v1.15.0", "the patch").message; !strings.Contains(m, "Talos "+reviewed) ||
		!strings.Contains(m, "name v1.15.0 in its mark") || !strings.HasSuffix(m, "\nthe patch") {
		t.Errorf("portBehind message = %q", m)
	}

	const lacks = "Talos " + reviewed + ", which its mark names, has no verify.go"
	if m := markMissing(p, "verify.go").message; m != lacks {
		t.Errorf("markMissing message = %q", m)
	}
}

// The Talos releases are those the pins of Talos's repository name, each once.
func TestTalosTags(t *testing.T) {
	var pins []khrespins.Pin

	const setter = "${" + compat.Repo + ".git}"

	for _, line := range []string{
		"TALOS: v1.15.0 # kpt-set: " + setter,
		"image: ghcr.io/siderolabs/talos:v1.14.7 # kpt-set: ghcr.io/siderolabs/talos:" + setter,
		"OTHER: v1.15.0 # kpt-set: " + setter,
		"GIT: 2.56.1-r3 # kpt-set: ${https://packages.wolfi.dev/os?name=git}",
	} {
		ps, ok := khrespins.Parse(line)
		if !ok {
			t.Fatalf("%q is not a pin", line)
		}

		pins = append(pins, ps...)
	}

	if got, want := talosTags(pins), []string{reviewed, "v1.15.0"}; !slices.Equal(got, want) {
		t.Errorf("talosTags() = %v, want %v", got, want)
	}
}
