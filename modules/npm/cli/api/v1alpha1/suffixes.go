// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// The setter suffixes a Transformer writes after its package's page URL, each
// with a part of the version it resolves. The bare setter holds the version, and
// its SemVer parts are the ?semver/ setters.
const (
	// SuffixName is the package's name.
	SuffixName = "?name"
)
