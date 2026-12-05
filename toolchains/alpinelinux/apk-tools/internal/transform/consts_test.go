// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

// Shared fixture values for the transform tests: Alpine package versions, none
// of them SemVer.
const (
	pkgGit         = "git"
	opensslV111w   = "1.1.1w-r1"
	opensslV354    = "3.5.4-r0"
	opensslV3510   = "3.5.10-r2"
	opensslV360RC1 = "3.6.0_rc1-r0"
	gitV2460       = "2.46.0-r0"
	gitV24711      = "2.47.1-r10"
	preV20Beta2    = "2.0_beta2-r0"

	// Setter URLs in the other documented forms: Alpine's package site, and Wolfi.
	pkgsGitURL  = "https://pkgs.alpinelinux.org/packages?branch=v3.23&repo=main&name=git"
	wolfiGitURL = "https://packages.wolfi.dev/os?name=git"
)
