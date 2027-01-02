// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

func TestIsSetter(t *testing.T) {
	for setter, want := range map[string]bool{
		Setter("git"): true, "https://github.com/siderolabs/talos.git": false,
	} {
		if got := IsSetter(setter); got != want {
			t.Errorf("IsSetter(%q) = %t, want %t", setter, got, want)
		}
	}
}

// A Wolfi package version gives its upstream release's tag; anything else is
// an error.
func TestReleaseTag(t *testing.T) {
	const want = "v2.15.0"
	for _, version := range []string{"2.15.0-r0", "2.15.0-r3", "2.15.0-r12", "2.15.0-r19"} {
		if got, err := ReleaseTag(version); err != nil || got != want {
			t.Errorf("ReleaseTag(%q) = %q, %v; want %q", version, got, err, want)
		}
	}

	for _, version := range []string{"2.15.0", want, "2.15.0-r", "-r3", "2.15.0-rc1"} {
		if got, err := ReleaseTag(version); err == nil {
			t.Errorf("ReleaseTag(%q) = %q, want an error", version, got)
		}
	}
}

// marks returns the pins contents, a YAML file, marks.
func marks(t *testing.T, contents string) []marker.Pin {
	t.Helper()

	pins, err := marker.Read("a/env.yaml", contents)
	if err != nil {
		t.Fatal(err)
	}

	return pins
}

// The packages are those of Wolfi's markers, sorted by name, each once, and a file with
// none says so.
func TestPackagesOf(t *testing.T) {
	const (
		npm  = "A: 3.10.3 # pin: pkg:npm/prettier\n"
		gits = "GIT: 2.56.1-r3 # pin: pkg:apk/wolfi/git\n"
		goes = "GO: 1.27.4-r0 # pin: pkg:apk/wolfi/go-1.27\n"
	)

	got, err := PackagesOf(marks(t, npm+goes+gits))
	if want := []string{"git=2.56.1-r3", "go-1.27=1.27.4-r0"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("PackagesOf = %q, %v, want %q", got, err, want)
	}

	if got, err = PackagesOf(marks(t, gits+"B"+gits)); err == nil {
		t.Errorf("PackagesOf a package pinned twice = %q, want an error", got)
	}

	if _, err = PackagesOf(marks(t, npm)); !errors.Is(err, ErrNoPackages) {
		t.Errorf("PackagesOf no Wolfi package = %v, want ErrNoPackages", err)
	}
}

// Base is wolfi-base's tag and digest, of the one pin of it.
func TestBase(t *testing.T) {
	var (
		value = "latest@sha256:" + strings.Repeat("0f", 32)
		pin   = "BASE: " + value + " # pin: pkg:oci/wolfi-base?repository_url=" + BaseSetter + "\n"
		other = "O: " + value + " # pin: pkg:oci/other?repository_url=cgr.dev/chainguard/other\n"
	)

	for name, c := range map[string]struct {
		contents, want string
		ok, fails      bool
	}{
		"pinned":       {contents: other + pin, want: value, ok: true},
		"not pinned":   {contents: other},
		"pinned twice": {contents: pin + "B" + pin, fails: true},
	} {
		got, ok, err := Base(marks(t, c.contents))
		if got != c.want || ok != c.ok || (err != nil) != c.fails {
			t.Errorf("%s: Base = %q, %t, %v; want %q, %t", name, got, ok, err, c.want, c.ok)
		}
	}
}
