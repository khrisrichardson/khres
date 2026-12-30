// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package behind

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// full matches a whole version: its three numbers, and what makes it a pre-release.
var full = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?(?:\+.*)?$`)

// bound is the newest that a client may be.
type bound struct {
	major, minor uint64
	// newest is the newest version, or nil when any patch of the minor release may be.
	newest *semver.Version
}

// boundOf returns the bound that template, of a client, has for a server at version.
func boundOf(template, version string) (bound, error) {
	of := full.FindStringSubmatch(version)
	if of == nil {
		return bound{}, fmt.Errorf("its version %q is not a whole one, as v1.2.3", version)
	}

	whole := strings.HasSuffix(template, "."+patch)
	text := strings.NewReplacer(major, of[1], minor, of[2], patch, of[3]).Replace(template)

	if whole {
		text += of[4]
	}

	is, err := semver.NewVersion(text)
	if err != nil {
		return bound{}, fmt.Errorf("the client's version %q: %w", text, err)
	}

	b := bound{major: is.Major(), minor: is.Minor()}
	if whole {
		b.newest = is
	}

	return b, nil
}

// String returns what the newest version is, to print.
func (b bound) String() string {
	if b.newest != nil {
		return "v" + b.newest.String()
	}

	return fmt.Sprintf("v%d.%d, any patch", b.major, b.minor)
}

// allowed returns the range of the versions that b does.
func (b bound) allowed() string {
	if b.newest != nil {
		return "<=" + b.newest.String()
	}

	return fmt.Sprintf("<%d.%d.0", b.major, b.minor+1)
}

// passed reports whether version is newer than b allows. A pre-release of the next minor
// release is.
func (b bound) passed(version string) (bool, error) {
	is, err := semver.NewVersion(version)
	if err != nil {
		return false, fmt.Errorf("its version %q: %w", version, err)
	}

	if b.newest != nil {
		return is.GreaterThan(b.newest), nil
	}

	return is.Major() > b.major || is.Major() == b.major && is.Minor() > b.minor, nil
}

// stated matches each version that a range states, whole or in part.
var stated = regexp.MustCompile(`\d+(?:\.\d+){0,2}(?:-[0-9A-Za-z.-]+)?`)

// empty reports whether no version is in the range allowed. What a range has starts at a
// version it states or right after one, or at the first of all, so it asks about those.
func empty(allowed string) bool {
	within, err := semver.NewConstraint(allowed)
	if err != nil {
		return false
	}

	starts := []*semver.Version{semver.New(0, 0, 0, "", "")}

	for _, text := range stated.FindAllString(allowed, -1) {
		if v, err := semver.NewVersion(text); err == nil {
			patched, minored, majored := v.IncPatch(), v.IncMinor(), v.IncMajor()
			starts = append(starts, v, &patched, &minored, &majored)
		}
	}

	return !slices.ContainsFunc(starts, within.Check)
}

// at returns file and line, to print.
func at(file string, line int) string { return file + ":" + strconv.Itoa(line) }
