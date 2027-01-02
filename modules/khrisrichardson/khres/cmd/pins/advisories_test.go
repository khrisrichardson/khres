// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"

	"dagger/pins/updates"
)

// githubTool is a pin that osv.dev knows no package for.
const githubTool = "pkg:github/example/tool"

// gemMirror is the address of a registry of Ruby packages.
const gemMirror = "https://gems.example.com/mirror"

// init registers the registry of Ruby packages, as a package outside this module does, and
// one whose packages osv.dev has no ecosystem for.
//
//nolint:gochecknoinits // a registration is for the whole program, whatever test is run
func init() {
	registry.Register(registry.Kind{
		Type: "gem", Hosts: []string{"rubygems.org"}, Datasource: "rubygems", Ecosystem: rubyGems,
		Example: gemMirror,
	})
	registry.Register(registry.Kind{
		Type: "hex", Hosts: []string{"hex.pm"}, Datasource: "hex",
		Example: "https://hex.example.com",
	})
}

// TestOSVPackage checks how osv.dev is asked about each kind of pin.
func TestOSVPackage(t *testing.T) {
	const module = "example.com/Tool"

	for purl, want := range map[string]osv.Package{
		"pkg:npm/%40scope/widget":     {Ecosystem: osv.Npm, Name: "@scope/widget"},
		"pkg:cargo/widget":            {Ecosystem: osv.CratesIO, Name: "widget"},
		"pkg:apk/wolfi/git":           {Ecosystem: osv.Wolfi, Name: "git"},
		"pkg:golang/example.com/tool": {Ecosystem: osv.Go, Name: module},
		"pkg:pypi/my-tool":            {Ecosystem: "PyPI", Name: "my-tool"},
		"pkg:gem/my-tool":             {Ecosystem: rubyGems, Name: "my-tool"},
		"pkg:hex/tool":                {},
		"pkg:apk/alpine/git":          {},
		githubTool:                    {},

		"pkg:npm/widget?repository_url=https://npm.example": {},
		"pkg:npm/widget?download_url=https://npm.example/x": {},
		"pkg:gem/my-tool?repository_url=" + gemMirror:       {},
	} {
		got, ok, err := osvPackage(updates.Release{Purl: purl, Symbol: module})
		if err != nil || got != want || ok != (want != osv.Package{}) {
			t.Errorf("%s: %+v, %v, %v; want %+v", purl, got, ok, err, want)
		}
	}
}

// Two pins of a package with names of their own for it both have its vulnerabilities, and the
// package is asked about once.
func TestVulnerabilitiesOf(t *testing.T) {
	const purl, version, id = "pkg:npm/widget", "1.0.0", "GHSA-1"

	releases := []updates.Release{
		{Purl: purl, Symbol: "widgetVersion", Version: version},
		{Purl: purl, Symbol: "WIDGET", Version: version},
		{Purl: purl, Symbol: "WIDGET", Version: "1.0.1"},
		{Purl: githubTool, Version: version},
	}
	widget := osv.Package{Ecosystem: osv.Npm, Name: "widget", Version: version}

	got, err := vulnerabilitiesOf(releases,
		func(pkgs []osv.Package) (map[osv.Package][]string, error) {
			if len(pkgs) != 2 || !slices.Contains(pkgs, widget) {
				t.Errorf("asked about %v; want widget at each version once", pkgs)
			}

			return map[osv.Package][]string{widget: {id}}, nil
		})
	if err != nil {
		t.Fatal(err)
	}

	want := map[updates.Release][]string{releases[0]: {id}, releases[1]: {id}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("vulnerabilitiesOf = %v; want %v", got, want)
	}
}
