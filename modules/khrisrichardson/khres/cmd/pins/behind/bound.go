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

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// full matches a whole version: its three numbers, and what follows them.
var full = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?(?:\+.*)?$`)

// prerelease matches what follows the numbers of a pre-release, such as -rc.1, and leaves out
// what a package or an image adds after it. A -dev counts only with a number, since some images
// of a release have a -dev beside them, with more tools in it.
var prerelease = regexp.MustCompile(`^(?i:(-(?:` +
	`(?:alpha|beta|canary|milestone|m|next|nightly|preview|pre|rc|snapshot)(?:[.-]?\d+(?:\.\d+)*)?` +
	`|dev[.-]?\d+(?:\.\d+)*))(?:[.-].*)?)$`)

// bound is the newest that a client may be.
type bound struct {
	major, minor uint64
	// newest is the newest version, or nil when any patch of the minor release may be.
	newest *semver.Version
}

// boundOf returns the bound that template, of a client, has for server.
func boundOf(template string, server *marker.Pin) (bound, error) {
	of := full.FindStringSubmatch(server.Version)
	if of == nil {
		return bound{}, fmt.Errorf("its version %q is not a whole one, as v1.2.3", server.Version)
	}

	whole := strings.HasSuffix(template, "."+patch)
	text := strings.NewReplacer(major, of[1], minor, of[2], patch, of[3]).Replace(template)

	if whole {
		text += unreleased(server.Purl, of[4])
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

// unreleased returns what of suffix, which follows the numbers of a version of purl, makes it
// a pre-release, or "" for nothing. Go modules, npm packages and crates have semantic
// versions, where any suffix does. Elsewhere it may as well say how the release was
// packaged, as the -r0 of a Wolfi package and the -debian-12 of an image do.
func unreleased(purl, suffix string) string {
	for _, semantic := range []string{"pkg:cargo/", "pkg:golang/", "pkg:npm/"} {
		if strings.HasPrefix(purl, semantic) {
			return suffix
		}
	}

	if of := prerelease.FindStringSubmatch(suffix); of != nil {
		return of[1]
	}

	return ""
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
