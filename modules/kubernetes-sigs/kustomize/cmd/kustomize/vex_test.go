// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

const (
	vexDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	vexRepo   = "ghcr.io/org/khres-git-git"
)

// An image's purl names it by digest, with its repository as a qualifier, as
// the purl spec's Go library writes it.
func TestOCIPURL(t *testing.T) {
	got, err := ociPURL(vexRepo + "@" + vexDigest)
	if err != nil {
		t.Fatal(err)
	}

	const want = "pkg:oci/khres-git-git@" + vexDigest + "?repository_url=ghcr.io%2Forg%2Fkhres-git-git"
	if got != want {
		t.Errorf("ociPURL = %s, want %s", got, want)
	}

	if _, err := ociPURL(vexRepo + ":v1"); err == nil {
		t.Error("ociPURL accepted an image by tag")
	}
}
