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

// marks returns the pins contents, a YAML file, marks.
func marks(t *testing.T, contents string) []marker.Pin {
	t.Helper()

	pins, err := marker.Read(inYAML, contents)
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
