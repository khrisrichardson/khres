// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/transform/floors"
	"dagger/transform/updates"
)

// TestHeldFixes checks what the floors make of the planted pins under each kind of rule,
// and what the receipt says: the pins that move, and the fix held, with its rule.
func TestHeldFixes(t *testing.T) {
	const (
		widget = plantedMod + ":7: example.com/widget v1.0.0 has GO-0000-0001, which v1.2.0 fixes"
		git    = plantedWolfi + ":3: git 2.50.0-r0 has CVE-0000-0001, which 2.50.0-r1 fixes"
		policy = updates.File

		moved, gitMoved = "example.com/widget v1.2.0", "2.50.0-r1"
	)

	rule := func(matches, states string) string {
		return "packageRules:\n- {description: planted, " + matches + ", " + states + "}\n"
	}
	of := func(purl string) string { return "matchDepNames: [" + purl + "]" }

	for _, c := range []struct {
		name, policy  string
		widget, wolfi bool
		held          string
	}{
		{"no rule", rule(of("pkg:npm/widget"), "allowedVersions: 1"), true, true, ""},
		{"any version", rule(of("pkg:golang/**"), `allowedVersions: "*"`), true, true, ""},
		{
			"a range with the fix",
			rule(of(plantedWidget), `allowedVersions: "< 2.0.0"`),
			true, true, "",
		},
		{
			"a range without it",
			rule(of(plantedWidget), `allowedVersions: "< 1.1.0"`),
			false, true, widget + ", but " + policy + " allows < 1.1.0: planted",
		},
		{
			"approval", rule(of(plantedWidget), "dependencyDashboardApproval: true"), false, true,
			widget + ", but " + policy + " leaves it for someone to approve: planted",
		},
		{
			"lifted by another", rule(of(plantedGadget), `allowedVersions: "< 0.5.0"`), false, true,
			widget + ". That moves example.com/gadget from v0.4.0 to v0.5.0 in " + plantedMod +
				", but " + policy + " allows < 0.5.0: planted",
		},
		{
			"lifted in a module that reads it",
			rule("matchFileNames: ["+plantedReader+"]", "dependencyDashboardApproval: true"),
			false, true,
			widget + ". That moves example.com/gadget from v0.4.0 to v0.5.0 in " + plantedReader +
				", but " + policy + " leaves it for someone to approve: planted",
		},
		{
			"approval of a Wolfi pin",
			rule(of(plantedGit), "dependencyDashboardApproval: true"),
			true, false,
			git + ", but " + policy + " leaves it for someone to approve: planted",
		},
		{
			"a range of a Wolfi pin", rule(of(plantedGit), `allowedVersions: "< 3.0.0"`), true, false,
			git + ", but " + policy + " allows < 3.0.0, a range that cannot be read for an APK: planted",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := tree.Files{updates.File: c.policy, floors.File: plantedAdvisories}
			maps.Copy(source, plantedPins)

			floored, err := floors.Of(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}

			var edits strings.Builder
			for _, e := range floored.Edits {
				edits.WriteString(e.Contents)
			}

			for to, moves := range map[string]bool{moved: c.widget, gitMoved: c.wolfi} {
				if strings.Contains(edits.String(), to) != moves {
					t.Errorf("the edits are\n%s\nwant them to have %s: %v", &edits, to, moves)
				}
			}

			run := outcome.NewRun("transform held-fixes", "v0.0.0")
			judgeHeld(run, floored)

			if got := messages(run); got != c.held {
				t.Errorf("held-fixes finds %q; want %q", got, c.held)
			}

			if len(run.Artifacts) != len(plantedPins) {
				t.Errorf("held-fixes examined %d files; want %d", len(run.Artifacts), len(plantedPins))
			}
		})
	}
}

// messages returns what run finds, each at its file and line, a line each.
func messages(run *sarif.Run) string {
	found := make([]string, len(run.Results))

	for i, r := range run.Results {
		at := r.Locations[0].PhysicalLocation
		found[i] = fmt.Sprintf("%s:%d: %s",
			*at.ArtifactLocation.URI, *at.Region.StartLine, *r.Message.Text)
	}

	return strings.Join(found, "\n")
}

// A policy or advisories that cannot be read are an error, never a tree with nothing held.
func TestHeldFixesUnread(t *testing.T) {
	for name, c := range map[string]struct{ policy, record string }{
		"the policy":     {"packageRules: 1\n", plantedAdvisories},
		"the advisories": {"", "{"},
	} {
		source := tree.Files{updates.File: c.policy, floors.File: c.record}
		maps.Copy(source, plantedPins)

		if _, err := floors.Of(t.Context(), source); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
