// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import "testing"

// talosSource is the purl of the repository the tests' Git setters name.
const talosSource = "pkg:github/siderolabs/talos"

// Each form of setter names its source by its purl, and a part of a pin names
// the same source as the pin.
func TestSourceOf(t *testing.T) {
	const (
		talos      = "https://github.com/siderolabs/talos.git"
		shellcheck = "https://github.com/koalaman/shellcheck/releases/latest/download/" +
			"shellcheck-*.linux.x86_64.tar.gz"
		download = "https://cli.example.dev/releases/latest/tool-linux-x64.zip"
	)

	for setter, want := range map[string]Source{
		"https://packages.wolfi.dev/os?name=cosign-3": {Purl: "pkg:apk/wolfi/cosign-3"},
		talos:                                    {Purl: talosSource},
		talos + commitSuffix:                     {Purl: talosSource},
		talos + "?next":                          {Purl: talosSource, Policy: "next"},
		shellcheck:                               {Purl: "pkg:github/koalaman/shellcheck"},
		shellcheck + assetSuffix:                 {Purl: "pkg:github/koalaman/shellcheck"},
		"https://www.npmjs.com/package/prettier": {Purl: "pkg:npm/prettier"},
		"https://www.npmjs.com/package/@scope/rule": {Purl: "pkg:npm/%40scope/rule"},
		"https://crates.io/crates/serde":            {Purl: "pkg:cargo/serde"},
		"ghcr.io/siderolabs/talos": {
			Purl: "pkg:oci/talos?repository_url=ghcr.io%2Fsiderolabs%2Ftalos",
		},
		"docker.io/alpine:3": {Purl: "pkg:oci/alpine?repository_url=docker.io%2Falpine"},
		"localhost:5000/app@sha256:0": {
			Purl: "pkg:oci/app?repository_url=localhost:5000%2Fapp",
		},
		download: {
			Purl: "pkg:generic/tool-linux-x64.zip?download_url=" +
				"https:%2F%2Fcli.example.dev%2Freleases%2Flatest%2Ftool-linux-x64.zip",
		},
	} {
		got, err := SourceOf(setter)
		if err != nil || got != want {
			t.Errorf("SourceOf(%q) = %+v, %v; want %+v", setter, got, err, want)
		}
	}
}

// A setter that names a file, or a URL in no form its host serves, names no
// source.
func TestSourceOfRefuses(t *testing.T) {
	for _, setter := range []string{
		daggerTOML,
		daggerTOML + "@linux/arm64",
		"talos-next",
		"https://packages.wolfi.dev/os",
		"https://packages.wolfi.dev/other?name=git",
		"https://github.com/siderolabs/talos",
		"https://github.com/siderolabs/talos/tree/main",
		"https://www.npmjs.com/search?q=prettier",
		"https://crates.io/search?q=taplo",
	} {
		if got, err := SourceOf(setter); err == nil {
			t.Errorf("SourceOf(%q) = %+v; want an error", setter, got)
		}
	}
}
