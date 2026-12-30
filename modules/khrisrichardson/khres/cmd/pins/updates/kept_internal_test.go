// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// Only what a rule states keeps a pin from a version: a range without it, or approval. A
// commit after a release is in a range that has the release, and an APK in none but "*".
func TestStates(t *testing.T) {
	const (
		golang, apk = "pkg:golang/example.com/widget", "pkg:apk/wolfi/git"
		commit      = "v1.2.1-0.20261201000000-0123456789ab"
		candidate   = "v2.0.0-rc.1"
		early       = "v0.0.0-20261201000000-0123456789ab"
	)

	below := policy.Update{AllowedVersions: belowTwo, Description: "v2 has no generator"}
	every := policy.Update{AllowedVersions: "*"}
	approval := policy.Update{AllowedVersions: "*", Approval: "someone reads it first"}
	unstable := policy.Update{AllowedVersions: "*", PreReleases: true}
	disabled := policy.Update{AllowedVersions: "*", Disabled: "a script moves it"}

	for _, c := range []struct {
		name     string
		u        policy.Update
		purl, to string
		says     string
	}{
		{"no rule, a new major version", policy.Update{}, golang, "v2.0.0", ""},
		{"no rule, a pre-release", policy.Update{}, golang, candidate, "it is a pre-release"},
		{"no rule, a commit", policy.Update{}, golang, commit, ""},
		{"no rule, an APK", policy.Update{}, apk, "3.0.0-r0", ""},
		{"any, a commit", every, golang, early, ""},
		{"any, a pre-release", every, golang, candidate, "says ignoreUnstable: false"},
		{"pre-releases too", unstable, golang, candidate, ""},
		{"any, an APK", every, apk, "3.0.0-r0", ""},
		{"in the range", below, golang, "v1.9.0", ""},
		{"beyond it", below, golang, "v2.0.0", "allows < 2.0.0: v2 has no generator"},
		{"a pre-release of what is beyond it", below, golang, candidate, "allows < 2.0.0"},
		{"a commit in it", below, golang, commit, ""},
		{"a commit before any release", below, golang, early, ""},
		{"a commit beyond it", below, golang, "v2.0.1-0.20261201000000-0123456789ab", "allows"},
		{"no version", below, golang, "canary", "allows < 2.0.0"},
		{"an APK in it", below, apk, "1.9.0-r0", "< 2.0.0, a range that cannot be read for an APK: v2"},
		{"approval", approval, golang, "v1.0.1", "someone to approve: someone reads it first"},
		{"disabled", disabled, golang, "v1.0.1", "to something else, by enabled: false: a script"},
		{"approval of an APK", approval, apk, "1.9.0-r0", "someone to approve"},
	} {
		got := states(&c.u, &marker.Pin{Purl: c.purl}, c.to)
		if (got == "") != (c.says == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: states(%s) = %q; want it to say %q", c.name, c.to, got, c.says)
		}
	}
}

// A rule keeps the pins it matches and no other, a source without a policy keeps a release
// from a pre-release alone, and one with a policy that cannot be read is an error.
func TestKept(t *testing.T) {
	kept, err := Kept(t.Context(), tree.Files{
		File: "packageRules:\n- description: why\n  matchDepNames: [pkg:npm/widget]\n" +
			"  matchFileNames: [" + aFile + "]\n  allowedVersions: \"< 2.0.0\"\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	for file, keeps := range map[string]bool{aFile: true, bFile: false} {
		why := kept(&marker.Pin{File: file, Purl: "pkg:npm/widget"}, "2.0.0")
		if (why != "") != keeps {
			t.Errorf("the pin of %s: %q; want a reason to be there: %v", file, why, keeps)
		}
	}

	kept, err = Kept(t.Context(), tree.Files{})
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		from, to string
		keeps    bool
	}{
		{"1.4.0", "2.4.0", false},
		{"1.4.0", "2.4.0-rc.1", true},
		{"2.4.0-beta.1", "2.4.0-rc.1", false},
	} {
		why := kept(&marker.Pin{Purl: "pkg:cargo/widget", Version: c.from}, c.to)
		if (why != "") != c.keeps {
			t.Errorf("without a policy, from %s to %s: %q; want a reason: %v", c.from, c.to, why, c.keeps)
		}
	}

	if _, err := Kept(t.Context(), tree.Files{File: notARule}); err == nil {
		t.Error("Kept of an option that is not a rule's: want an error")
	}
}
