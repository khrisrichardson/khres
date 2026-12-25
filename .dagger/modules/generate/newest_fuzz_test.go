// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/semver"
)

// full is a release tag as SemVer writes one: v, three numbers with no leading zero, and
// nothing after them.
var full = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

// FuzzNewestRelease checks that the newest release is one of the tags, three numbers
// after a v, that no other such tag is above, and that it is an error only when no tag is
// such a version.
func FuzzNewestRelease(f *testing.F) {
	for _, tags := range []string{
		"",
		"v1.2.3",
		"refs/tags/v1.2.3 refs/tags/v1.10.0 refs/tags/v1.9.9",
		"cmd/tool/v1.2.3 1.2.3",
		"v1.2.3 v1.3.0-rc.1 v2 v2.0 v1.2.4+build",
		"not-a-tag",
	} {
		f.Add(tags)
	}

	f.Fuzz(func(t *testing.T, listed string) {
		tags := strings.Fields(listed)
		for i := range tags {
			tags[i] = strings.TrimPrefix(tags[i], "refs/tags/")
		}

		got, err := newestRelease(strings.Fields(listed))
		if err == nil && (!full.MatchString(got) || !slices.Contains(tags, got)) {
			t.Errorf("newestRelease(%q) = %q, which is no release of them", tags, got)
		}

		for _, tag := range tags {
			if full.MatchString(tag) && (err != nil || semver.Compare(tag, got) > 0) {
				t.Errorf("newestRelease(%q) = %q, %v, though %s is above it", tags, got, err, tag)
			}
		}
	})
}
