// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package hosts names the public hosts that packages and advisories come from, in the one
// place that names them.
//
// A workspace may name another host in place of each, in update-policy.yaml, or keep what
// osv.dev says in advisories.json. So code that asks one of these reads first what the
// workspace says, and code that names one by itself would pass over that.
package hosts

import "slices"

const (
	// GoProxy serves Go modules.
	GoProxy = "proxy.golang.org"
	// GoChecksumDatabase says which content each version of a Go module has.
	GoChecksumDatabase = "sum.golang.org"
	// Npm serves npm packages.
	Npm = "registry.npmjs.org"
	// CratesIndex serves the index of crates.io, which cargo reads.
	CratesIndex = "index.crates.io"
	// PyPI serves Python packages.
	PyPI = "pypi.org"
	// Wolfi serves Wolfi's packages.
	Wolfi = "packages.wolfi.dev"
	// OSV says which vulnerabilities each version of a package has.
	OSV = "api.osv.dev"
)

// WolfiRepository is the address of Wolfi's one repository of packages.
const WolfiRepository = "https://" + Wolfi + "/os"

// all are the hosts.
var all = []string{GoProxy, GoChecksumDatabase, Npm, CratesIndex, PyPI, Wolfi, OSV}

// All returns each host.
func All() []string {
	return slices.Clone(all)
}
