// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package sources_test

import (
	"testing"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/sources"
)

func TestConstructors(t *testing.T) {
	for got, want := range map[string]string{
		sources.Wolfi("git"):                  "pkg:apk/wolfi/git",
		sources.Npm("prettier"):               "pkg:npm/prettier",
		sources.Npm("@scope/rule"):            "pkg:npm/%40scope/rule",
		sources.Cargo("taplo-cli"):            "pkg:cargo/taplo-cli",
		sources.GitHub("siderolabs", "talos"): "pkg:github/siderolabs/talos",
		sources.Image(
			"ghcr.io/siderolabs/talos",
		): "pkg:oci/talos?repository_url=ghcr.io%2Fsiderolabs%2Ftalos",
		sources.Download(
			"https://cli.example.dev/latest/tool-linux-x64.zip",
		): "pkg:generic/tool-linux-x64.zip" +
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
