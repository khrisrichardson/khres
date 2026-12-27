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
		shellcheck = "https://github.com/koalaman/shellcheck/releases/latest/download/" +
			"shellcheck-*.linux.x86_64.tar.gz"
		download   = "https://cli.example.dev/releases/latest/tool-linux-x64.zip"
		nextPolicy = "next"
	)

	for setter, want := range map[string]Source{
		"https://packages.wolfi.dev/os?name=libstdc++": {Purl: "pkg:apk/wolfi/libstdc%2B%2B"},
		"https://packages.wolfi.dev/os?name=cosign-3":  {Purl: "pkg:apk/wolfi/cosign-3"},
		talosSetter:                                 {Purl: talosSource},
		talosSetter + commitSuffix:                  {Purl: talosSource},
		talosSetter + "?next":                       {Purl: talosSource, Policy: nextPolicy},
		talosSetter + "?semver/minor":               {Purl: talosSource},
		talosSetter + "?next?semver/minor":          {Purl: talosSource, Policy: nextPolicy},
		talosSetter + "?next" + commitSuffix:        {Purl: talosSource, Policy: nextPolicy},
		shellcheck:                                  {Purl: "pkg:github/koalaman/shellcheck"},
		shellcheck + assetSuffix:                    {Purl: "pkg:github/koalaman/shellcheck"},
		"https://www.npmjs.com/package/prettier":    {Purl: "pkg:npm/prettier"},
		"https://www.npmjs.com/package/@scope/rule": {Purl: "pkg:npm/%40scope/rule"},
		"https://crates.io/crates/serde":            {Purl: "pkg:cargo/serde"},
		"ghcr.io/siderolabs/talos": {
			Purl: "pkg:oci/talos?repository_url=ghcr.io%2Fsiderolabs%2Ftalos",
		},
		"docker.io/alpine?name:tag@digest": {
			Purl: "pkg:oci/alpine?repository_url=docker.io%2Falpine",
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

// Each form of setter has the purl that marks it, as readable as purl allows,
// a release's file by its name, and the name of an asset none.
func TestPurl(t *testing.T) {
	const asset = "https://github.com/koalaman/shellcheck/releases/latest/download/" +
		"shellcheck-*.linux.x86_64.tar.gz"

	for setter, want := range map[string]string{
		"https://packages.wolfi.dev/os?name=libstdc++": "pkg:apk/wolfi/libstdc++",
		"https://crates.io/crates/a%20b":               "pkg:cargo/a%20b",
		"https://packages.wolfi.dev/os?name=cosign-3":  "pkg:apk/wolfi/cosign-3",
		talosSetter:           talosSource,
		talosSetter + "?next": talosSource,
		"https://www.npmjs.com/package/@scope/rule": "pkg:npm/@scope/rule",
		taploSetter: "pkg:cargo/taplo-cli",
		"ghcr.io/siderolabs/talos": "pkg:oci/talos?repository_url=" +
			"ghcr.io/siderolabs/talos",
		asset: "pkg:github/koalaman/shellcheck?file_name=" +
			"shellcheck-*.linux.x86_64.tar.gz",
		asset + assetSuffix: "",
		"https://example.dev/latest/a.zip": "pkg:generic/a.zip?download_url=" +
			"https://example.dev/latest/a.zip",
		// Unescaped, the & would start another qualifier.
		"https://example.dev/a&y=2": "pkg:generic/a%26y%3D2?download_url=" +
			"https:%2F%2Fexample.dev%2Fa%26y%3D2",
		"https://example.dev/a.zip?x=1&y=2": "pkg:generic/a.zip%3Fx%3D1%26y%3D2?download_url=" +
			"https:%2F%2Fexample.dev%2Fa.zip%3Fx%3D1%26y%3D2",
	} {
		got, err := Purl(setter)
		if err != nil || got != want {
			t.Errorf("Purl(%q) = %q, %v; want %q", setter, got, err, want)
		}
	}

	if got, err := Purl(daggerTOML); err == nil {
		t.Errorf("Purl(%q) = %q; want an error", daggerTOML, got)
	}
}
