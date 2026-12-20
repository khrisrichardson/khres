// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package sources

import (
	"strings"
	"testing"
)

// The purls of the sources the tests name.
const (
	gitPurl   = "pkg:apk/wolfi/git"
	talosPurl = "pkg:github/siderolabs/talos"
)

func TestConstructors(t *testing.T) {
	repository, err := Repository("github.com/siderolabs/talos")
	if err != nil {
		t.Fatal(err)
	}

	for got, want := range map[string]string{
		Wolfi("git"):                      gitPurl,
		Npm("prettier"):                   "pkg:npm/prettier",
		Npm("@scope/rule"):                "pkg:npm/%40scope/rule",
		Cargo("taplo-cli"):                "pkg:cargo/taplo-cli",
		GitHub("siderolabs", "talos"):     talosPurl,
		repository:                        talosPurl,
		Image("ghcr.io/siderolabs/talos"): "pkg:oci/talos?repository_url=ghcr.io%2Fsiderolabs%2Ftalos",
		Download("https://cli.example.dev/latest/tool-linux-x64.zip"): "pkg:generic/tool-linux-x64.zip" +
			"?download_url=https:%2F%2Fcli.example.dev%2Flatest%2Ftool-linux-x64.zip",
	} {
		if got != want {
			t.Errorf("got %q; want %q", got, want)
		}

		if err := canonical(got); err != nil {
			t.Errorf("%q: %v", got, err)
		}
	}
}

func TestRepositoryRefusesOtherHosts(t *testing.T) {
	for _, repo := range []string{
		"gitlab.com/owner/name", "github.com/owner", "github.com/owner/name/sub", "github.com//name",
	} {
		if purl, err := Repository(repo); err == nil {
			t.Errorf("Repository(%q) = %q; want an error", repo, purl)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	for _, s := range []*Sources{
		{},
		{Requires: []string{gitPurl}},
		{Requires: []string{gitPurl, talosPurl}, Policies: map[string]string{talosPurl: "next"}},
	} {
		contents, err := Marshal("# header\n", s)
		if err != nil {
			t.Fatal(err)
		}

		if !strings.HasPrefix(contents, "# header\nrequires:") {
			t.Errorf("Marshal = %q; want the header, then requires", contents)
		}

		parsed, err := Parse(contents)
		if err != nil {
			t.Fatalf("Parse(%q): %v", contents, err)
		}

		if len(parsed.Requires) != len(s.Requires) || len(parsed.Policies) != len(s.Policies) {
			t.Errorf("Parse(Marshal(%+v)) = %+v", s, parsed)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for name, contents := range map[string]string{
		"unknown field":       "requires: []\nversions: []\n",
		"version":             "requires: [pkg:apk/wolfi/git@2.47.0]\n",
		"not canonical":       "requires: [pkg:GitHub/siderolabs/talos]\n",
		"not a purl":          "requires: [git]\n",
		"twice":               "requires: [pkg:apk/wolfi/git, pkg:apk/wolfi/git]\n",
		"out of order":        "requires: [pkg:github/siderolabs/talos, pkg:apk/wolfi/git]\n",
		"policy not required": "requires: []\npolicies: {pkg:github/siderolabs/talos: next}\n",
		"empty policy": "requires: [pkg:github/siderolabs/talos]\n" +
			"policies: {pkg:github/siderolabs/talos: ''}\n",
	} {
		if _, err := Parse(contents); err == nil {
			t.Errorf("%s: Parse(%q) succeeded; want an error", name, contents)
		}
	}
}

func TestMarshalRefusesWhatParseRefuses(t *testing.T) {
	if _, err := Marshal("", &Sources{Requires: []string{talosPurl, gitPurl}}); err == nil {
		t.Error("Marshal of sources out of order succeeded; want an error")
	}
}
