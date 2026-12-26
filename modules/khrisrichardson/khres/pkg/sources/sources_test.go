// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package sources

import (
	"testing"

	packageurl "github.com/package-url/packageurl-go"
)

func TestConstructors(t *testing.T) {
	for got, want := range map[string]string{
		Wolfi("git"):                      "pkg:apk/wolfi/git",
		Npm("prettier"):                   "pkg:npm/prettier",
		Npm("@scope/rule"):                "pkg:npm/%40scope/rule",
		Cargo("taplo-cli"):                "pkg:cargo/taplo-cli",
		GitHub("siderolabs", "talos"):     "pkg:github/siderolabs/talos",
		Image("ghcr.io/siderolabs/talos"): "pkg:oci/talos?repository_url=ghcr.io%2Fsiderolabs%2Ftalos",
		Download("https://cli.example.dev/latest/tool-linux-x64.zip"): "pkg:generic/tool-linux-x64.zip" +
			"?download_url=https:%2F%2Fcli.example.dev%2Flatest%2Ftool-linux-x64.zip",
	} {
		if got != want {
			t.Errorf("got %q; want %q", got, want)
		}

		if p, err := packageurl.FromString(got); err != nil || p.ToString() != got || p.Version != "" {
			t.Errorf("%q reads as %+v, %v; want itself, with no version", got, p, err)
		}
	}
}
