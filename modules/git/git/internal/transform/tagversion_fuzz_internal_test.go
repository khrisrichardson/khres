// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"strconv"
	"strings"
	"testing"
)

// FuzzPrefixedTagVersion checks that a version read out of a tag name is the
// tag's own suffix, as written, after a prefix with no digits, and is at least
// major.minor.
func FuzzPrefixedTagVersion(f *testing.F) {
	for _, tag := range []string{
		"go1.27.4", "helm-chart-4.12.0", "router@0.321.2", "kustomize/v5.8.3",
		"weekly.2010-12-15.1", "weekly.2011-11-09", "release.r60", "v1.2.3",
		"2026_06_11.a9c61ff", "a-", "-1.2", "x@09.1", "go1.27rc1", "app/v1.0.0-beta.1+build.7",
	} {
		f.Add(tag)
	}

	f.Fuzz(func(t *testing.T, tag string) {
		rest, sv := prefixedTagVersion(tag)
		if sv == nil {
			if rest != "" {
				t.Fatalf("%q: no version but rest %q", tag, rest)
			}

			return
		}

		if !strings.HasSuffix(tag, rest) || rest == tag {
			t.Fatalf("%q: version %q is not a proper suffix of the tag", tag, rest)
		}

		if prefix := strings.TrimSuffix(tag, rest); strings.ContainsAny(prefix, "0123456789") {
			t.Fatalf("%q: prefix %q has digits", tag, prefix)
		}

		if !versionRe.MatchString(rest) || !strings.Contains(rest, ".") {
			t.Fatalf("%q: %q is not at least major.minor", tag, rest)
		}

		if sv.Original() != rest {
			t.Fatalf("%q: parsed %q, want it as written, %q", tag, sv.Original(), rest)
		}
	})
}

// FuzzDateTagVersion checks that a dated tag is read as year.month.day, with a
// month and a day in range, and that nothing else is read as a date.
func FuzzDateTagVersion(f *testing.F) {
	for _, tag := range []string{
		"2026_06_11.a9c61ff", "2026_06_11", "2026_13_01", "2026_00_10", "2026_06_32",
		"2026-06-11", "v2026_06_11", "2026_06_11.", "0000_01_01",
	} {
		f.Add(tag)
	}

	f.Fuzz(func(t *testing.T, tag string) {
		sv := dateTagVersion(tag)
		if sv == nil {
			return
		}

		if !dateTagRe.MatchString(tag) {
			t.Fatalf("%q: read as a date but is not one", tag)
		}

		if sv.Minor() < 1 || sv.Minor() > 12 || sv.Patch() < 1 || sv.Patch() > 31 {
			t.Fatalf("%q: month or day out of range in %s", tag, sv)
		}

		if year, _ := strconv.ParseUint(tag[:4], 10, 64); year != sv.Major() {
			t.Fatalf("%q: year %d, want %d", tag, sv.Major(), year)
		}
	})
}
