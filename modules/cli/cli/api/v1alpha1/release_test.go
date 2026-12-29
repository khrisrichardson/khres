// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
)

// The names this package keeps for package asset's answer as they do there.
func TestReleaseNames(t *testing.T) {
	const (
		setter = "https://github.com/example/tool/releases/latest/download/tool-linux-amd64"
		value  = "v1.14.7@sha256:82"
	)

	want, err := asset.Of("example/tool", "tool-linux-amd64", "v1.14.7", "sha256:82")
	if err != nil {
		t.Fatal(err)
	}

	of, err := v1alpha1.AssetOf("example/tool", want.Name, want.Tag, want.Digest)
	if err != nil || of != want {
		t.Errorf("AssetOf = %+v, %v; want %+v", of, err, want)
	}

	one, ok, err := v1alpha1.PinnedAsset(setter, value)
	if err != nil || !ok || one != want {
		t.Errorf("PinnedAsset = %+v, %v, %v; want %+v", one, ok, err, want)
	}

	all, err := v1alpha1.PinnedAssets(map[string]string{setter: value})
	if err != nil || !slices.Equal(all, []asset.Asset{want}) {
		t.Errorf("PinnedAssets = %+v, %v; want %+v", all, err, want)
	}

	rawURL, suffix := v1alpha1.SplitSetter(setter + v1alpha1.SuffixTag)
	if rawURL != setter || suffix != asset.SuffixTag {
		t.Errorf("SplitSetter = %q, %q; want %q, %q", rawURL, suffix, setter, asset.SuffixTag)
	}
}
