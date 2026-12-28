// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package wolfios reads the Wolfi packages a module pins, in YAML or Go: the pins
// whose marker names a package of Wolfi, as # pin: pkg:apk/wolfi/git. A module
// installs what they pin, on the pinned Wolfi image, so a package is named once,
// beside its version. It also reads them by the setters of an env.yaml, as
// ${https://packages.wolfi.dev/os?name=git}.
//
// It is a Go package, not a Dagger module, so every module that installs
// Wolfi packages reads them the same way.
package wolfios

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// wolfiPackages is a Wolfi package pin's setter up to its query, which names the
// package, as in ${https://packages.wolfi.dev/os?name=git}.
const wolfiPackages = "https://packages.wolfi.dev/os?"

// BaseSetter is the setter of the pinned wolfi-base image, its repository: the
// image Wolfi packages install on. A module whose env.yaml pins it provides
// the image.
const BaseSetter = "cgr.dev/chainguard/wolfi-base"

// Setter returns the setter that pins the version of the Wolfi package name.
func Setter(name string) string {
	return wolfiPackages + "name=" + name
}

// IsSetter reports whether setter pins a Wolfi package, which Package names.
func IsSetter(setter string) bool {
	return strings.HasPrefix(setter, wolfiPackages)
}

// Package returns the name of the Wolfi package setter pins, from its ?name=
// query. A second ? starts metadata, such as ?arch, which the pin transformer
// also leaves out of the package it resolves. The name is read as a path
// segment is, its %XX escapes decoded and a + kept, as in libstdc++, as the pin
// transformer reads it. It fails on a setter that is not a Wolfi package's or
// names none.
func Package(setter string) (string, error) {
	query, ok := strings.CutPrefix(setter, wolfiPackages)
	if !ok {
		return "", fmt.Errorf("${%s} pins no Wolfi package", setter)
	}

	query, _, _ = strings.Cut(query, "?")
	for field := range strings.SplitSeq(query, "&") {
		key, value, _ := strings.Cut(field, "=")
		if key != "name" {
			continue
		}

		name, err := url.PathUnescape(value)
		if err != nil {
			return "", fmt.Errorf("${%s}: %w", setter, err)
		}

		if name == "" {
			break
		}

		return name, nil
	}

	return "", fmt.Errorf("${%s} names no package", setter)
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

// ErrNoPackages is Packages' error for a file that pins no Wolfi package, so a
// caller for which that is no fault can tell it from one that is.
var ErrNoPackages = errors.New("pins no Wolfi package")

// Packages returns the Wolfi packages that env, the contents of an env.yaml,
// pins, as the name=version that apk add takes. The name is the setter's ?name=
// query and the version is what the setter writes, so a module names each
// package once, in its setter, and an upgrade is the one edit the pin transformer
// makes there. They are sorted by name, so the apk add, and the cache key Dagger
// derives from it, is the same however the file orders them.
//
// It fails on a setter it cannot read and on a package pinned twice, since a pin
// read wrong installs the wrong package, and wraps ErrNoPackages when env pins
// none, since a module that installs what env pins would then install nothing.
// Its error names the module's env.yaml.
func Packages(env []byte) ([]string, error) {
	packages, err := pinnedPackages(env)

	return packages, khrespins.InEnv(err)
}

// pinnedPackages is Packages, its errors unnamed.
func pinnedPackages(env []byte) ([]string, error) {
	pins, err := khrespins.Packages(env, func(setter string) (string, bool, error) {
		if !IsSetter(setter) {
			return "", false, nil
		}

		name, err := Package(setter)

		return name, true, err
	}, ErrNoPackages)
	if err != nil {
		return nil, err
	}

	packages := make([]string, 0, len(pins))
	for _, name := range slices.Sorted(maps.Keys(pins)) {
		packages = append(packages, name+"="+pins[name])
	}

	return packages, nil
}
