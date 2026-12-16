// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	imgname "github.com/google/go-containerregistry/pkg/name"
)

// TestReleaseTag checks that only a release version is a release tag.
func TestReleaseTag(t *testing.T) {
	for tag, want := range map[string]bool{
		"v0.2.0": true, "v10.0.12": true,
		"v1.0.0-rc.1": false, "1h": false, "latest": false, "v1.2": false,
		"1cdfc5b73e43b5ad3caa4724e096922e74016cfb": false,
	} {
		if got := releaseTag.MatchString(tag); got != want {
			t.Errorf("releaseTag.MatchString(%q) = %v, want %v", tag, got, want)
		}
	}
}

// TestWriteOnce checks that a tag naming nothing is pushed, one naming the
// image already is not, and one naming another image fails.
func TestWriteOnce(t *testing.T) {
	const (
		a = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		b = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)

	tag, err := imgname.NewTag("ghcr.io/o/khres-git-git:v0.2.0")
	if err != nil {
		t.Fatal(err)
	}

	if ref, err := writeOnce(tag, "", a); ref != "" || err != nil {
		t.Errorf("writeOnce(none) = %q, %v, want a push", ref, err)
	}

	if ref, err := writeOnce(tag, a, a); ref != "ghcr.io/o/khres-git-git@"+a || err != nil {
		t.Errorf("writeOnce(same) = %q, %v, want the image by digest", ref, err)
	}

	if _, err := writeOnce(tag, b, a); err == nil {
		t.Error("writeOnce(another) succeeded, want a failure")
	}
}

// TestCandidateTag checks that an image is published first under the build's
// version, a valid tag that is no release tag.
func TestCandidateTag(t *testing.T) {
	for _, c := range []struct{ version, want string }{
		{"v0.0.0-20261216120000-1cdfc5b73e43", "v0.0.0-20261216120000-1cdfc5b73e43"},
		{"v1.2.3+incompatible", "v1.2.3-incompatible"},
		{"", "v0.2.0-candidate"},
		{"v0.2.0", "v0.2.0-candidate"},
	} {
		got := candidateTag("v0.2.0", c.version)
		if got != c.want {
			t.Errorf("candidateTag(v0.2.0, %q) = %q, want %q", c.version, got, c.want)
		}

		if _, err := imgname.NewTag("ghcr.io/o/khres-git-git:" + got); err != nil {
			t.Errorf("candidateTag(v0.2.0, %q) = %q, not a tag: %v", c.version, got, err)
		}
	}
}
