// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"

	"dagger/pins/updates"
)

// TestOSVPackage checks how osv.dev is asked about each kind of pin.
func TestOSVPackage(t *testing.T) {
	const module = "example.com/Tool"

	for purl, want := range map[string]osv.Package{
		"pkg:npm/%40scope/widget":     {Ecosystem: osv.Npm, Name: "@scope/widget"},
		"pkg:cargo/widget":            {Ecosystem: osv.CratesIO, Name: "widget"},
		"pkg:apk/wolfi/git":           {Ecosystem: osv.Wolfi, Name: "git"},
		"pkg:golang/example.com/tool": {Ecosystem: osv.Go, Name: module},
		"pkg:github/example/tool":     {},

		"pkg:npm/widget?repository_url=https://npm.example": {},
		"pkg:npm/widget?download_url=https://npm.example/x": {},
	} {
		got, ok, err := osvPackage(updates.Release{Purl: purl, Symbol: module})
		if err != nil || got != want || ok != (want != osv.Package{}) {
			t.Errorf("%s: %+v, %v, %v; want %+v", purl, got, ok, err, want)
		}
	}
}
