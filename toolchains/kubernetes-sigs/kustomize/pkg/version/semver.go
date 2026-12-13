// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version

import (
	"regexp"
	"strings"
)

// The parts of the SemVer filter expressions: each component a named capture
// group a SemVer policy builds the version from, as semver.org's regular
// expression names them.
const (
	semverMajor = `(?P<major>0|[1-9]\d*)`
	semverMinor = `(?P<minor>0|[1-9]\d*)`
	semverPatch = `(?P<patch>0|[1-9]\d*)`
	// semverRest is the optional pre-release and build metadata, to the end of the name.
	semverRest = `(?:-(?P<prerelease>(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)` +
		`(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?` +
		`(?:\+(?P<buildmetadata>[0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`
)

// SemVerExpr matches a SemVer version with an optional "v", whose minor and patch
// may be left out, as in v1, 1.2 and v1.2.3-rc.1, with a named capture group for
// each component.
const SemVerExpr = `^v?` + semverMajor + `(?:\.` + semverMinor + `)?` +
	`(?:\.` + semverPatch + `)?` + semverRest

// FullSemVerExpr matches a SemVer version with an optional "v" and all of major,
// minor and patch, as in v1.2.3 and 1.2.3-rc.1 but not 1.2, with the named capture
// groups of SemVerExpr.
const FullSemVerExpr = `^v?` + semverMajor + `\.` + semverMinor + `\.` + semverPatch +
	semverRest

// PrefixedSemVerExpr returns SemVerExpr for a name that starts with prefix, matched
// literally: with the prefix "charts/foo/", it matches charts/foo/v1.2.3.
func PrefixedSemVerExpr(prefix string) string {
	return `^` + regexp.QuoteMeta(prefix) + strings.TrimPrefix(SemVerExpr, `^`)
}

// DefaultSemVer returns filter and pol with the defaults of a source whose versions
// are SemVer names: a filter of expr when filter sets neither an exact match nor an
// expression, and a SemVer policy when pol sets no strategy, with pol's unset
// fields filled in. Either may be nil, and is then created.
func DefaultSemVer(filter *Filter, pol *Policy, expr string) (*Filter, *Policy) {
	if filter == nil {
		filter = &Filter{}
	}

	if filter.Equals == nil && filter.RegExp == nil {
		filter.RegExp = &RegExp{Expr: expr}
	}

	if pol == nil {
		pol = &Policy{}
	}

	if pol.Alphabetical == nil && pol.Numerical == nil && pol.SemVer == nil {
		pol.SemVer = &SemVer{}
	}

	pol.Default()

	return filter, pol
}
