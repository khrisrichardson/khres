// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package wolfios reads the Wolfi packages a module pins, in YAML or Go: the pins
// whose marker names a package of Wolfi, as # pin: pkg:apk/wolfi/git. A module
// installs what they pin, on the pinned Wolfi image, so a package is named once,
// beside its version.
//
// It is a Go package, not a Dagger module, so every module that installs
// Wolfi packages reads them the same way.
package wolfios

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// wolfiPackages is a Wolfi package pin's setter up to its query, which names the
// package, as in ${https://packages.wolfi.dev/os?name=git}.
const wolfiPackages = hosts.WolfiRepository + "?"

// BaseSetter is the setter of the pinned wolfi-base image, its repository: the
// image Wolfi packages install on. A module that pins it provides
// the image.
const BaseSetter = "cgr.dev/chainguard/wolfi-base"

// Setter returns the setter that pins the version of the Wolfi package name.
func Setter(name string) string {
	return wolfiPackages + "name=" + name
}

// IsSetter reports whether setter pins a Wolfi package.
func IsSetter(setter string) bool {
	return strings.HasPrefix(setter, wolfiPackages)
}

// Pinned returns the name of the Wolfi package pin is of, as its marker names it,
// pkg:apk/wolfi/<name>, and false for a pin of anything else.
func Pinned(pin *marker.Pin) (name string, ok bool) {
	return pin.Of("apk", "wolfi")
}

// Base returns what pins mark wolfi-base at, its tag and digest as
// latest@sha256:digest, and false when none does. It fails when several do.
func Base(pins []marker.Pin) (base string, ok bool, err error) {
	for i := range pins {
		if of, isImage := pins[i].Image(); !isImage || of != BaseSetter {
			continue
		}

		if ok {
			return "", false, fmt.Errorf("%s is pinned twice", BaseSetter)
		}

		base, ok = pins[i].Value(), true
	}

	return base, ok, nil
}

// PackagesOf returns the Wolfi packages pins mark, as the name=version that apk add
// takes, sorted by name, so the apk add, and the cache key Dagger derives from it, is
// the same however a file orders them. It fails on a package pinned twice, since one of
// the two would not be what is installed, and with ErrNoPackages when pins mark none.
func PackagesOf(pins []marker.Pin) ([]string, error) {
	versions := map[string]string{}

	for i := range pins {
		name, ok := Pinned(&pins[i])
		if !ok {
			continue
		}

		if _, twice := versions[name]; twice {
			return nil, fmt.Errorf("%s is pinned twice", name)
		}

		versions[name] = pins[i].Version
	}

	if len(versions) == 0 {
		return nil, ErrNoPackages
	}

	packages := make([]string, 0, len(versions))
	for _, name := range slices.Sorted(maps.Keys(versions)) {
		packages = append(packages, name+"="+versions[name])
	}

	return packages, nil
}

// ReleaseTag returns the upstream release tag of a Wolfi package version, such
// as v2.15.0 for 2.15.0-r3. Wolfi writes a version as the upstream release, -r
// and its own revision, a number; the release's tag is the release with a v.
// It fails on a version not written so, such as 2.15.0 or 2.15.0-rc1.
func ReleaseTag(version string) (string, error) {
	release, revision, ok := strings.Cut(version, "-r")
	if !ok || release == "" || revision == "" || strings.ContainsFunc(revision, func(r rune) bool {
		return r < '0' || r > '9'
	}) {
		return "", fmt.Errorf("%q is not a Wolfi package version, such as 2.15.0-r3", version)
	}

	return "v" + release, nil
}

// ErrNoPackages is PackagesOf's error for pins that mark no Wolfi package, so a
// caller for which that is no fault can tell it from one that is.
var ErrNoPackages = errors.New("pins no Wolfi package")
