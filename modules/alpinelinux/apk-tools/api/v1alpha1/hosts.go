// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// Hosts are the hosts this transformer's setters may name, the one list of
// them: a setter that names one must be in its form, or the run fails.
var Hosts = []string{
	"dl-cdn.alpinelinux.org",
	"pkgs.alpinelinux.org",
	"packages.wolfi.dev",
}
