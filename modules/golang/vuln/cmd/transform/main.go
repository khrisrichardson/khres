// Package main is a Dagger module that keeps the vulnerabilities
// vuln-validate accepts to those that still need accepting.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import "dagger/vuln-transform/internal/dagger"

// VulnTransform keeps the accepted vulnerabilities to those that still need
// accepting.
type VulnTransform struct {
	// Database is the vulnerability database the caller gives, if any.
	Database *dagger.Directory
}

// New returns the generator, scanning with database when one is given.
func New(
	// The Go vulnerability database to scan with, the one vuln-validate is
	// given, so what this drops is what its checks no longer need accepted.
	// Without one it asks vuln.go.dev.
	// +optional
	database *dagger.Directory,
) *VulnTransform {
	return &VulnTransform{Database: database}
}
