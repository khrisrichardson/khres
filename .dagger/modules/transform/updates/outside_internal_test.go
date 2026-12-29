// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// A version is allowed when it is in the range a rule states, or a patch of the pin's
// when none does. A pre-release needs a rule that says so, unless the pin is at one.
func TestKeeps(t *testing.T) {
	const (
		npm, apk = "pkg:npm/vitest", "pkg:apk/wolfi/git"
		none     = "no rule of " + File

		oldest, vitest, candidate, git = "1.0.0", "5.0.4", "6.0.0-rc.1", "2.56.1-r4"
	)

	below := policy.Update{AllowedVersions: belowTwo, Description: "v2 has no generator"}
	every := policy.Update{AllowedVersions: "*"}

	for _, c := range []struct {
		name         string
		u            policy.Update
		purl, at, to string
		says         string
	}{
		{"in the range", below, npm, oldest, "v1.9.0", ""},
		{"beyond it", below, npm, oldest, "2.0.0", "< 2.0.0: v2 has no generator"},
		{"no version", below, npm, oldest, "canary", "< 2.0.0"},
		{"a patch", policy.Update{}, npm, vitest, "5.0.5", ""},
		{"a minor release", policy.Update{}, npm, vitest, "5.1.2", none},
		{"no full version", policy.Update{}, npm, latest, latest, none},
		{"an APK", policy.Update{}, apk, git, "2.56.1-r5", none + " says what it may move to"},
		{
			"an APK in a range",
			policy.Update{AllowedVersions: "< 3.0.0-0"},
			apk, git,
			"2.56.1-r5", "< 3.0.0-0",
		},
		{"an APK that had no revision", every, apk, "2.56.1", "2.98.0-r0", ""},
		{"any", every, npm, vitest, "6.0.0", ""},
		{"any APK", every, apk, git, "2.98.0-r0", ""},
		{"any name", every, npm, latest, latest, ""},
		{"a pre-release", every, npm, vitest, candidate, "pre-release"},
		{"a pre-release of one", every, npm, "6.0.0-beta.1", candidate, ""},
		{
			"a pre-release, allowed",
			policy.Update{AllowedVersions: "*", PreReleases: true},
			npm, vitest,
			candidate, "",
		},
	} {
		got := keeps(&c.u, &marker.Pin{Purl: c.purl, Version: c.at}, c.to)
		if (got == "") != (c.says == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: keeps(%s to %s) = %q; want it to say %q", c.name, c.at, c.to, got, c.says)
		}
	}
}

// Pins of one package are kept from what any of them is. One with a Transformer of its
// own does not follow the policy, and a source without one keeps none from any.
func TestOutside(t *testing.T) {
	stated := tree.Files{
		toolFile: "apiVersion: github.com/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: " + next + "\n",
		File: "packageRules:\n- description: why\n  matchDepNames: [pkg:npm/widget]\n" +
			"  matchFileNames: [" + aFile + "]\n  allowedVersions: \"*\"\n",
	}
	maps.Copy(stated, files)

	pins, err := khrespins.Marked(t.Context(), stated)
	if err != nil {
		t.Fatal(err)
	}

	at := map[string]marker.Pin{}
	for i := range pins {
		at[pins[i].File+" "+pins[i].Purl] = pins[i]
	}

	widgetA, widgetB := at[aFile+" pkg:npm/widget"], at[bFile+" pkg:npm/widget"]

	of, err := Outside(t.Context(), stated, passes)
	if err != nil {
		t.Fatal(err)
	}

	if why := of([]marker.Pin{widgetA})("2.0.0"); why != "" {
		t.Errorf("the pin its rule covers is kept from 2.0.0: %s", why)
	}

	if why := of([]marker.Pin{widgetA, widgetB})("2.0.0"); !strings.Contains(why, "~1.0.0") {
		t.Errorf("both pins: %q; want the one with no rule to take patches alone", why)
	}

	if of([]marker.Pin{at[bFile+" pkg:github/example/tool"]}) != nil {
		t.Error("a pin whose Transformer is explicit follows the policy")
	}

	if of, err := Outside(t.Context(), files, passes); err != nil || of != nil {
		t.Errorf("Outside without a policy = %v, %v; want none", of != nil, err)
	}

	stated[File] = notARule
	if _, err := Outside(t.Context(), stated, passes); err == nil {
		t.Error("Outside of an option that is not a rule's: want an error")
	}
}

// Of the versions there are, the ones in the range a rule states are allowed, in order.
func TestWithin(t *testing.T) {
	const good, next = "v1.9.0", "v1.10.0"

	p, err := policy.Read("packageRules:\n- description: v2 is another tool\n" +
		"  matchDepNames: ['pkg:golang/**']\n  allowedVersions: '< 2.0.0'\n")
	if err != nil {
		t.Fatal(err)
	}

	pin := marker.Pin{Purl: "pkg:golang/example.com/x", Version: "v1.2.0"}
	got := Within(p, &pin, []string{good, next, "v2.0.0+incompatible"})

	if want := []string{good, next}; !slices.Equal(got, want) {
		t.Errorf("Within = %q; want %q", got, want)
	}
}

// A private module stays where it is whatever a rule allows, and any other moves as the
// rules say.
func TestOutsideRequired(t *testing.T) {
	of, err := OutsideRequired(t.Context(), tree.Files{
		File: "env:\n  GOPRIVATE: example.com/Team\npackageRules:\n- description: tested here\n" +
			"  matchDepNames: ['pkg:golang/**']\n  allowedVersions: '*'\n",
	}, passes)
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{
		"example.com/Team/lib": IsPrivate, "example.com/other": "",
	} {
		pin := marker.Pin{
			Symbol: path, Purl: "pkg:golang/" + strings.ToLower(path), Version: "v1.0.0",
		}
		if why := of([]marker.Pin{pin})("v1.1.0"); why != want {
			t.Errorf("%s is kept from v1.1.0 since %q; want %q", path, why, want)
		}
	}
}
