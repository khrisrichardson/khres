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
