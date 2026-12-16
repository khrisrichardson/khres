// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestParseApk(t *testing.T) {
	db := "P:ca-certificates-bundle\nV:20251003-r0\n\n" +
		"P:cosign-3\nV:3.0.2-r1\nF:usr\nF:usr/bin\nR:cosign\n" +
		"F:usr/share/doc/cosign\nR:README.md\n\n"

	a, err := parseApk("cosign-3", db, nil)
	if err != nil {
		t.Fatal(err)
	}

	if a.Version != "3.0.2-r1" {
		t.Errorf("Version = %q, want 3.0.2-r1", a.Version)
	}

	want := []string{"/usr/bin/cosign", "/usr/share/doc/cosign/README.md"}
	if !slices.Equal(a.Files, want) {
		t.Errorf("Files = %v, want %v, the package's files without its directories", a.Files, want)
	}
	// apk add cosign installs cosign-3, which provides it: no package is
	// named cosign.
	if p, err := parseApk("cosign", db, nil); err != nil || p.Version != "" {
		t.Errorf("parseApk(cosign) = %+v, %v, want no version", p, err)
	}
}

func TestNoSuchPackage(t *testing.T) {
	const (
		name    = "cosign-9"
		missing = "ERROR: unable to select packages:\n" +
			"  " + name + " (no such package):\n" +
			"    required by: world[" + name + "]\n"
		unreachable = "ERROR: https://packages.wolfi.dev/os: temporary error (try again later)\n"
		conflict    = "ERROR: unable to select packages:\n" +
			"  cosign-3-3.0.2-r1:\n" +
			"    breaks: world[cosign-3=3.0.1-r0]\n"
	)

	cases := []struct {
		stderr, name string
		want         bool
	}{
		{missing, name, true},
		{missing, "cosign", false},
		{missing, "osign-9", false},
		{unreachable, name, false},
		{conflict, "cosign-3", false},
		{"", name, false},
	}
	for _, c := range cases {
		if got := noSuchPackage(c.stderr, c.name); got != c.want {
			t.Errorf("noSuchPackage(%q, %q) = %v, want %v", c.stderr, c.name, got, c.want)
		}
	}
}
