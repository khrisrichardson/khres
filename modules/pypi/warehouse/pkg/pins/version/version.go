// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package version reads and orders the versions of Python packages, as PEP 440 does, and
// registers that order for their pins, so a program that holds a floor to rises has it when it
// imports this package alone.
package version

import (
	"fmt"
	"strings"

	pep440 "github.com/aquasecurity/go-pep440-version"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

//nolint:gochecknoinits // an owner registers its order in init, as a database/sql driver does
func init() {
	khrespins.RegisterOrder(func(setter string) bool {
		return strings.HasPrefix(setter, "pkg:pypi/")
	}, Compare)
}

// Compare returns how the versions a and b order, as cmp.Compare does. It fails when either
// is no version of PEP 440, as a range, a name or a date with a letter, which has no order.
func Compare(a, b string) (int, error) {
	first, err := parse(a)
	if err != nil {
		return 0, err
	}

	second, err := parse(b)
	if err != nil {
		return 0, err
	}

	return first.Compare(second), nil
}

// Same reports whether a and b are two ways to write one version, as 1.0 and v1.0.0 are. What
// PEP 440 does not read is the same as itself alone.
func Same(a, b string) bool {
	if a == b {
		return true
	}

	order, err := Compare(a, b)

	return err == nil && order == 0
}

// IsEarly reports whether version is one that pip takes only when it is asked for it: a
// pre-release, or a release still in development.
func IsEarly(version string) bool {
	v, err := parse(version)

	return err == nil && v.IsPreRelease()
}

// parse reads version.
func parse(version string) (pep440.Version, error) {
	v, err := pep440.Parse(version)
	if err != nil {
		return v, fmt.Errorf("%q is no version of a Python package: %w", version, err)
	}

	return v, nil
}

// sources are how the name of a file with the source of a release ends, as pip installs them.
var sources = []string{".tar.gz", ".zip", ".tar.bz2", ".tar.xz", ".tgz", ".tar"}

// Of returns the version that file, the name of a file of the package that isName reports a
// name to be of, is of, and false for one that pip doesn't install, such as an installer for
// Windows. A wheel has its version between its name and what it runs on, and a release's source
// after its name, which may have dashes of its own.
func Of(file string, isName func(name string) bool) (version string, ok bool) {
	if wheel, isWheel := strings.CutSuffix(file, ".whl"); isWheel {
		name, rest, _ := strings.Cut(wheel, "-")
		if version, _, ok = strings.Cut(rest, "-"); ok && isName(name) {
			return version, true
		}

		return "", false
	}

	for _, ending := range sources {
		source, isSource := strings.CutSuffix(file, ending)
		if !isSource {
			continue
		}

		for at := range source {
			if source[at] == '-' && isName(source[:at]) {
				return source[at+1:], true
			}
		}
	}

	return "", false
}
