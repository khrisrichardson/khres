// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	pinsrenovate "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"
)

// A pin of another npm registry is asked there with a token alone, one whose login can't be
// read says so, and any other pin is as it was.
func TestAskable(t *testing.T) {
	const team, unread = "https://npm.example/team", "https://b.example"

	parsed, err := settings.Parse("//npm.example/:_authToken=a\n//registry.npmjs.org/:_authToken=b\n" +
		"//b.example/:_auth=c\n")
	if err != nil {
		t.Fatal(err)
	}

	for purl, want := range map[string]string{
		"pkg:npm/a?repository_url=" + team:             team,
		"pkg:npm/a?repository_url=npm.example/team":    team,
		"pkg:npm/a?repository_url=https://c.example":   "",
		"pkg:npm/a?repository_url=" + unread:           "",
		"pkg:npm/a?download_url=https://npm.example/a": "",
		"pkg:npm/a":                              "",
		"pkg:cargo/a?repository_url=" + team:     "",
		"pkg:oci/a?repository_url=npm.example/a": "",
	} {
		pins := []pinsrenovate.Pin{{Purl: purl}}
		(&npmTokens{Tokens: parsed}).askable(pins)

		if got := pins[0].Registry; got != want {
			t.Errorf("%s is asked at %q, want %q", purl, got, want)
		}

		if says := pins[0].Untold != nil; says != (purl == "pkg:npm/a?repository_url="+unread) {
			t.Errorf("%s: %v; want a reason for the login that is no token alone", purl, pins[0].Untold)
		}

		none := []pinsrenovate.Pin{{Purl: purl}}
		(&npmTokens{}).askable(none)

		if none[0].Registry != "" || none[0].Untold != nil {
			t.Errorf("%s with no .npmrc: %+v; want it as it was", purl, none[0])
		}
	}
}
