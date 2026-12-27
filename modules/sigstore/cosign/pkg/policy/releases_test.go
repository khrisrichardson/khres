// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"slices"
	"strings"
	"testing"

	release "github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// A release's file is an asset once, by the name it has at its version, in YAML
// and in Go alike.
func TestReleaseAssets(t *testing.T) {
	const talosctl = "pkg:github/siderolabs/talos?file_name=talosctl-linux-amd64"

	inYAML, inGo := marked(t,
		[2]string{"v1.14.7" + sum, talosctl},
		[2]string{"v1.14.7" + sum, talosctl},
		[2]string{"v0.12.0" + sum, "pkg:github/o/r?file_name=r-*.zip"},
		[2]string{"latest" + sum, "pkg:oci/wolfi-base?repository_url=" + wolfiBase},
		[2]string{"v1.0.0", "pkg:github/o/r"},
	)
	want := []release.Asset{
		{
			Owner: "siderolabs", Repo: "talos", Name: "talosctl-linux-amd64",
			Tag: "v1.14.7", Digest: sum[1:],
		},
		{Owner: "o", Repo: "r", Name: "r-v0.12.0.zip", Tag: "v0.12.0", Digest: sum[1:]},
	}

	for _, pins := range [][]marker.Pin{inYAML, inGo} {
		assets, err := ReleaseAssets(pins)
		if err != nil || !slices.Equal(assets, want) {
			t.Errorf("ReleaseAssets of %s = %+v, %v; want %+v", pins[0].File, assets, err, want)
		}
	}

	if r, ok := Match([]Rule{{Image: talosRepo}}, want[0].Repository()); !ok ||
		r.Image != talosRepo {
		t.Errorf("a Rule naming the repository does not govern its assets")
	}
}

// A file no digest fixes is an error, never left out, on GitHub or elsewhere.
func TestReleaseAssetsRefusesMutable(t *testing.T) {
	for _, purl := range []string{
		"pkg:github/o/r?file_name=r.zip", "pkg:generic/x64.zip?download_url=" + crArchive,
	} {
		inYAML, inGo := marked(t, [2]string{"v1.14.7", purl})
		for _, pins := range [][]marker.Pin{inYAML, inGo} {
			if _, err := ReleaseAssets(pins); err == nil ||
				!strings.Contains(err.Error(), "not immutable") {
				t.Errorf("%s of %s with no digest: err = %v", purl, pins[0].File, err)
			}
		}
	}
}
