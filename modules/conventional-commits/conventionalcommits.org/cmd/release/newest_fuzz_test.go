// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/semver"
)

// FuzzNewest checks that the newest release is one of the tags, a full version with no
// prerelease, that no other such tag is above, and that there is none only when no tag is
// such a version.
func FuzzNewest(f *testing.F) {
	for _, tags := range []string{
		"",
		"v1.2.3",
		"refs/tags/v1.2.3 refs/tags/v1.10.0 refs/tags/v1.9.9",
		"modules/golang/go/v1.2.3 v0.1.0",
		"1.2.3 2.0.0",
		"v1.2.3 v1.3.0-rc.1 v2 v2.0 v1.2.4+build",
		"v18446744073709551616.0.0 v2.0.0",
	} {
		f.Add(tags)
	}

	f.Fuzz(func(t *testing.T, listed string) {
		tags := strings.Fields(listed)
		got := newest(tags)

		if got != "" && !slices.Contains(tags, got) && !slices.Contains(tags, "refs/tags/"+got) {
			t.Errorf("newest(%q) = %q, which is none of them", tags, got)
		}

		for _, tag := range tags {
			// A full version is its own canonical form, which drops a build's name.
			tag = strings.TrimPrefix(tag, "refs/tags/")
			if semver.Canonical(tag) != tag || !semver.IsValid(tag) || semver.Prerelease(tag) != "" {
				if tag == got && got != "" {
					t.Errorf("newest(%q) = %q, which is no release", tags, got)
				}

				continue
			}

			if got == "" || semver.Compare(tag, got) > 0 {
				t.Errorf("newest(%q) = %q, though %s is above it", tags, got, tag)
			}
		}
	})
}
