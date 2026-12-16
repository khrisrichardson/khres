// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// The setter suffixes a Transformer writes after its URL, each with a part of
// the version it resolves. The bare setter holds the version.
const (
	// SuffixArch is the package's architecture, such as x86_64.
	SuffixArch = "?arch"
	// SuffixBranch is the branch of the repository, such as v3.23.
	SuffixBranch = "?branch"
	// SuffixName is the package's name.
	SuffixName = "?name"
	// SuffixRepo is the repository, such as main.
	SuffixRepo = "?repo"
	// SuffixVersion is the version, as the bare setter holds it.
	SuffixVersion = "?version"
)
