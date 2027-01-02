// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package image_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/image"
)

// tagLatest is a tag, which names no digest.
const tagLatest = "latest"

const testDigest = "sha256:f451ed0bb366a673c00f8c785c525714aee443096c7e2376b7b98aa0b74c88d7"

// TestPinnedRefReadsWhatTheTransformerWrites checks PinnedRef against every setter the
// transformer writes for one tag: the bare one, with its ValueFn's tag@digest, and one per
// suffix of internal/provider's OciMetadata.GetMetadata, with that suffix's value. A suffix
// must split off whole, and the reference by digest must be the image at its tag and digest,
// or at its digest alone, whenever the value carries the digest.
func TestPinnedRefReadsWhatTheTransformerWrites(t *testing.T) {
	const (
		alpine = "docker.io/library/alpine"
		tag    = "3.23.8"
	)

	byTag, byDigest := alpine+":"+tag+"@"+testDigest, alpine+"@"+testDigest
	for _, tt := range []struct{ suffix, value, ref string }{
		{"", tag + "@" + testDigest, byTag},
		{":tag", tag, ""},
		{"@digest", testDigest, byDigest},
		{":tag@digest", tag + "@" + testDigest, byTag},
		{"?name", alpine, ""},
		{"?name:tag", alpine + ":" + tag, ""},
		{"?name@digest", byDigest, byDigest},
		{"?name:tag@digest", byTag, byTag},
	} {
		setter := alpine + tt.suffix

		gotImage, gotSuffix := image.SplitSetter(setter)
		if gotImage != alpine || gotSuffix != tt.suffix {
			t.Errorf("SplitSetter(%q) = %q, %q; want %q, %q",
				setter, gotImage, gotSuffix, alpine, tt.suffix)
		}

		if _, ref := image.PinnedRef(setter, tt.value); ref != tt.ref {
			t.Errorf("PinnedRef(%q, %q) ref = %q, want %q", setter, tt.value, ref, tt.ref)
		}
	}
}

// TestSplitSetterKeepsTheImageWhole checks the setters the grammar must not cut inside the
// image: a registry with a port, and the ?semver/<part> suffixes the transformer writes for a
// SemVer tag.
func TestSplitSetterKeepsTheImageWhole(t *testing.T) {
	const local = "localhost:5000/alpine"
	for setter, want := range map[string][2]string{
		local:                                 {local, ""},
		local + "?name:tag":                   {local, "?name:tag"},
		"docker.io/alpine?semver/major.minor": {"docker.io/alpine", "?semver/major.minor"},
		"registry.k8s.io/pause:tag":           {"registry.k8s.io/pause", ":tag"},
		// A suffix alone is of no image.
		image.SuffixNameTag: {"", image.SuffixNameTag},
	} {
		name, suffix := image.SplitSetter(setter)
		if name != want[0] || suffix != want[1] {
			t.Errorf("SplitSetter(%q) = %q, %q; want %q, %q",
				setter, name, suffix, want[0], want[1])
		}
	}
}

// TestPinnedRefWithoutDigest checks that a setter pinned to no digest yields no reference:
// the bare tag the transformer writes before it knows the digest, a SemVer part, and a
// @digest setter whose value is not one.
func TestPinnedRefWithoutDigest(t *testing.T) {
	const wolfi = "cgr.dev/chainguard/wolfi-base"
	for setter, value := range map[string]string{
		wolfi:                     tagLatest,
		wolfi + "?semver/major":   "3",
		wolfi + "@digest":         tagLatest,
		"registry.k8s.io/pause:x": "1.0",
	} {
		if _, ref := image.PinnedRef(setter, value); ref != "" {
			t.Errorf("PinnedRef(%q, %q) ref = %q, want none", setter, value, ref)
		}
	}
}
