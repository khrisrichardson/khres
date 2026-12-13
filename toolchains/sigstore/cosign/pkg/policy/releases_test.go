// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"slices"
	"strings"
	"testing"

	release "github.com/khrisrichardson/khres/toolchains/cli/cli/api/v1alpha1"
)

const talosAsset = "https://" + talosRepo + "/releases/latest/download/talosctl-linux-amd64"

func TestReleaseAssets(t *testing.T) {
	pins := slices.Concat(
		pin(t, "a.yaml", "K", "v1.14.7@sha256:82", "${"+talosAsset+"}"),
		pin(t, "b.yaml", "K", "v1.14.7@sha256:82", "${"+talosAsset+"}"),
		pin(t, cYAML, "I", "latest@sha256:f4", "${"+wolfiBase+"}"),
	)

	assets, err := ReleaseAssets(pins)
	if err != nil {
		t.Fatal(err)
	}

	want := release.Asset{
		Owner: "siderolabs", Repo: "talos", Name: "talosctl-linux-amd64",
		Tag: "v1.14.7", Digest: "sha256:82",
	}
	if len(assets) != 1 || assets[0] != want {
		t.Errorf("assets = %+v, want only %+v", assets, want)
	}

	if r, ok := Match([]Rule{{Image: talosRepo}}, want.Repository()); !ok ||
		r.Image != talosRepo {
		t.Errorf("a Rule naming the repository does not govern its assets")
	}

	pins = append(pins, pin(t, "d.yaml", "K", "v1.14.7", "${"+talosAsset+"}")...)
	if _, err := ReleaseAssets(pins); err == nil || !strings.Contains(err.Error(), "not immutable") {
		t.Errorf("an asset pinned without a digest: err = %v", err)
	}
}
