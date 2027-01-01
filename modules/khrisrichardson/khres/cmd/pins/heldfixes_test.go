// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/pins/floors"
	"dagger/pins/updates"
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

			run := outcome.NewRun("pins held-fixes", "v0.0.0")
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

// A pin with a fix and a second vulnerability that no version fixes takes the fix, and what
// is left is said of the version it ends at. A version that a record names is held, and is no
// fix. A pin whose fix has another vulnerability stays, and both are said.
func TestUnfixed(t *testing.T) {
	const left = " 1.2.0 has PLANTED-0000-0002, which no version fixes"

	for name, c := range map[string]struct {
		files                        map[string]string
		record, moved, unfixed, held string
	}{
		"npm": {
			files:  plantedNodes,
			record: besides(npmVulnerability, "npm", "@example/widget", affectsAll),
			moved:  "widget: 1.2.0", unfixed: "@example/widget" + left,
		},
		"a crate": {
			files:  plantedRusts,
			record: besides(crateVulnerability, "crates.io", "widget", affectsAll),
			moved:  "widget: 1.2.0", unfixed: "widget" + left,
		},
		"a Go module": {
			files:  plantedPins,
			record: besides(goVulnerability, "Go", "example.com/widget", affectsAll),
			moved:  "example.com/widget v1.2.0",
			unfixed: "example.com/widget v1.2.0 has PLANTED-0000-0002, " +
				"which no version fixes",
		},
		"a fix with another": {
			files:  plantedNodes,
			record: besides(npmVulnerability, "npm", "@example/widget", affectsNew),
			unfixed: "@example/widget 1.0.0 has GHSA-0000-0000-0001, which 1.2.0 fixes, " +
				"but that has PLANTED-0000-0002",
		},
		"a fix named": {
			files:  plantedNodes,
			record: besides(npmVulnerability, "npm", "@example/widget", affectsFix),
			held: "@example/widget 1.0.0 has GHSA-0000-0000-0001, which 1.2.0 fixes, " +
				"but PLANTED-0000-0002 names that version: pin another",
		},
		"a fix that brings in a version named": {
			files: plantedPins,
			record: strings.Replace(
				besides(goVulnerability, "Go", "example.com/gizmo", `"versions": ["1.5.0"]`),
				`{"example.com/gadget": "v0.5.0"}`,
				`{"example.com/gadget": "v0.5.0", "example.com/gizmo": "v1.5.0"}`, 1),
			moved: "2.50.0-r1",
			held: "example.com/widget v1.0.0 has GO-0000-0001, which v1.2.0 fixes. " +
				"That brings in example.com/gizmo v1.5.0 in " + plantedMod +
				", but PLANTED-0000-0002 names that version: pin another",
		},
		"a version named": {
			files: plantedNodes, record: plantedMalicious,
			held: "@example/widget 1.0.0 is a version that MAL-0000-0001 names, " +
				"with no fix: pin another",
		},
	} {
		source := tree.Files{floors.File: c.record}
		maps.Copy(source, c.files)

		floored, err := floors.Of(t.Context(), source)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		var edits, held strings.Builder
		for _, e := range floored.Edits {
			edits.WriteString(e.Contents)
		}

		for _, h := range floored.Held {
			held.WriteString(h.Message)
		}

		if !strings.Contains(edits.String(), c.moved) || (c.moved == "") != (edits.Len() == 0) {
			t.Errorf("%s: the edits are %q; want them to have %q", name, &edits, c.moved)
		}

		if got := strings.Join(floored.Unfixed, "; "); got != c.unfixed || held.String() != c.held {
			t.Errorf("%s: unfixed %q, held %q; want %q and %q", name, got, &held, c.unfixed, c.held)
		}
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

// The marked pins that no source reads are counted by kind: a tool's on GitHub,
// which none knows, a Wolfi pin in TOML, which Wolfi's source does not read, and a package of
// another registry than npm's, whose advisories are not of it. A file with
// only such pins was not examined, and one with a judged pin beside them was.
func TestUnread(t *testing.T) {
	const (
		both, alone, elsewhere = "d/tools.yaml", "e/env.yaml", "f/tools.toml"
		private                = "g/node.yaml"

		tool  = "b: v1.0.0 # pin: pkg:github/example/widget\n"
		wolfi = "a: 2.50.0-r0 # pin: " + plantedGit + "\n"
	)

	source := tree.Files{
		both: wolfi + tool, alone: tool,
		private:     "c: 1.0.0 # pin: " + plantedNpm + "?repository_url=https://own.example\n",
		elsewhere:   "a = \"2.50.0-r0\" # pin: " + plantedGit + "\n",
		plantedMod:  plantedPins[plantedMod],
		floors.File: plantedAdvisories,
	}

	left, err := floors.Unread(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	const want = "pins that no source of advisories reads: 1 pkg:apk/wolfi, 2 pkg:github, " +
		"1 pkg:npm of another registry"
	if got := left.String(); got != want {
		t.Errorf("Unread says %q; want %q", got, want)
	}

	if want := []string{alone, elsewhere, private}; !slices.Equal(left.Files, want) {
		t.Errorf("Unread leaves %q; want %q", left.Files, want)
	}

	floored, err := floors.Of(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{plantedMod, both}; !slices.Equal(floored.Files, want) {
		t.Errorf("Of judged %q; want %q", floored.Files, want)
	}
}

// The day is that the advisories state, and one that states none is judged and said to be
// undated. The day changes no edit, and one that cannot be read is an error.
func TestAskedOn(t *testing.T) {
	of := func(stated string) (*floors.Floored, error) {
		source := tree.Files{
			floors.File: strings.Replace(plantedAdvisories, "{", "{"+stated, 1),
		}
		maps.Copy(source, plantedPins)

		return floors.Of(t.Context(), source)
	}

	undated, err := of("")
	if err != nil {
		t.Fatal(err)
	}

	dated, err := of(`"askedOn": "2026-12-01",`)
	if err != nil {
		t.Fatal(err)
	}

	if len(undated.Edits) == 0 || !reflect.DeepEqual(dated.Edits, undated.Edits) {
		t.Errorf("the edits are %v with a day and %v without; want the same",
			dated.Edits, undated.Edits)
	}

	if got, want := asked(dated.AskedOn), floors.File+" was written on 2026-12-01"; got != want {
		t.Errorf("asked = %q; want %q", got, want)
	}

	if got := asked(undated.AskedOn); !strings.Contains(got, "does not say when") {
		t.Errorf("asked = %q; want it to say there is no day", got)
	}

	if got, err := of(`"askedOn": "lately",`); err == nil {
		t.Errorf("Of = %+v; want an error for a day that cannot be read", got)
	}
}

// With every marked pin read there is nothing to say.
func TestUnreadNone(t *testing.T) {
	left, err := floors.Unread(t.Context(), tree.Files(plantedPins))
	if err != nil || left.String() != "" {
		t.Errorf("Unread = %q, %v; want nothing", left, err)
	}
}

// A client's fix is held by the rule that ServerVersions writes, which the message names with
// the server: where it is past the server's version, and where it is across a minor release
// and no rule of the client's own lets it move there.
func TestHeldFixes_BehindServer(t *testing.T) {
	const widened = "packageRules:\n- description: planted\n  matchDepNames: [" + plantedGadget +
		"]\n  allowedVersions: \"*\"\n"

	for _, c := range []struct{ server, earlier, allows string }{
		{"1.4.2", "", "~0.4 <0.5.0"},
		{"1.4.2", widened, "<0.5.0"},
		{"1.5.2", "", "~0.4 <0.6.0"},
		{"1.5.2", widened, ""},
	} {
		source := tree.Files{
			plantedServerFile: "server: " + c.server + " # pin: pkg:github/example/server\n",
			floors.File:       plantedAdvisories,
		}
		maps.Copy(source, plantedPins)

		written, err := behindServer(t.Context(), source, c.earlier)
		if err != nil {
			t.Fatal(err)
		}

		source[updates.File] = written

		floored, err := floors.Of(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}

		if c.allows == "" {
			if len(floored.Held) != 0 {
				t.Errorf("at %s, by a rule that allows any: held %+v, want none", c.server, floored.Held)
			}

			continue
		}

		want := "That moves example.com/gadget from v0.4.0 to v0.5.0 in " + plantedMod + ", but " +
			updates.File + " allows " + c.allows + ": A client of pkg:github/example/server, which " +
			plantedServerFile + " has at " + c.server + ", stays at or behind it."

		if len(floored.Held) != 1 || !strings.Contains(floored.Held[0].Message, want) {
			t.Errorf("at %s: held %+v, want one that says %q", c.server, floored.Held, want)
		}
	}
}
