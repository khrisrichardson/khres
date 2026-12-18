// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"errors"
	"slices"
	"testing"
)

func TestPackages(t *testing.T) {
	env := `# The toolchain, and git for VCS stamping.
GO: 1.27.4-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=go-1.27}
BASE: latest@sha256:f4 # kpt-set: ${cgr.dev/chainguard/wolfi-base}
GIT: 2.56.1-r3 # kpt-set: ${https://packages.wolfi.dev/os?name=git?arch}
`

	got, err := Packages([]byte(env))
	if want := []string{"git=2.56.1-r3", "go-1.27=1.27.4-r0"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Packages = %q, %v; want %q, sorted by name, without the image pin", got, err, want)
	}

	image := "BASE: latest # kpt-set: ${cgr.dev/chainguard/wolfi-base}\n"
	if _, err := Packages([]byte(image)); !errors.Is(err, ErrNoPackages) {
		t.Errorf("Packages of no Wolfi pin = %v, want ErrNoPackages", err)
	}

	for _, bad := range []string{
		"A: 1 # kpt-set: no setter here\n",
		"A: 1 # kpt-set: ${https://packages.wolfi.dev/os?branch=main}\n",
		"A: 1 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n" +
			"B: 2 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
	} {
		if got, err := Packages([]byte(bad)); err == nil || errors.Is(err, ErrNoPackages) {
			t.Errorf("Packages(%q) = %q, %v; want an error", bad, got, err)
		}
	}
}

func TestPackage(t *testing.T) {
	for _, name := range []string{gitPackage, "libstdc++", "go-1.27"} {
		setter := Setter(name)
		if !IsSetter(setter) {
			t.Errorf("IsSetter(%q) = false", setter)
		}

		if got, err := Package(setter); err != nil || got != name {
			t.Errorf("Package(%q) = %q, %v; want %q", setter, got, err, name)
		}
	}

	const withArch = "https://packages.wolfi.dev/os?name=git?arch=aarch64"
	if got, err := Package(withArch); err != nil || got != gitPackage {
		t.Errorf("Package with ?arch = %q, %v; want git", got, err)
	}

	for _, setter := range []string{
		"https://packages.wolfi.dev/os?branch=main",
		"https://packages.wolfi.dev/os?name=%zz",
		"https://packages.wolfi.dev/os?name=",
		"https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git",
	} {
		if name, err := Package(setter); err == nil {
			t.Errorf("Package(%q) = %q; want an error", setter, name)
		}
	}

	if IsSetter("https://github.com/siderolabs/talos.git") {
		t.Error("IsSetter took a Git setter for a Wolfi package")
	}
}

// A Wolfi package version gives its upstream release's tag; anything else is
// an error.
func TestReleaseTag(t *testing.T) {
	const want = "v2.15.0"
	for _, version := range []string{"2.15.0-r3", "2.15.0-r12"} {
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
