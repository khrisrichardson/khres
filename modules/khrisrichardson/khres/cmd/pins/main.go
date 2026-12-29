// Package main is a Dagger module that looks up what is newer than a workspace's marked
// pins and moves them to it, and raises them past their known vulnerabilities.
//
// It works on any workspace: a pin is a version with a marker beside it, whatever file it
// is in, and update-policy.yaml, at the workspace's root, says which releases each may move
// to. Renovate looks the versions up, and Apply confirms each at its source.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import "dagger/pins/internal/dagger"

// Pins moves a workspace's pinned versions.
type Pins struct {
	// +private
	GitHubToken *dagger.Secret

	// +private
	ReleaseAgeDays int

	// +private
	PrivateModules *dagger.Directory

	// +private
	OneVersionGroups []string

	// +private
	AnyVersionGroups []string
}

// New takes the credentials that lookups may need, and what moves the pins.
func New(
	// GitHub token for GitHub's API, which limits unauthenticated reads to 60 an
	// hour: the lookups ask it for releases, and apply for the digests of their files.
	// +optional
	githubToken *dagger.Secret,
	// How many days ago a release must have been published for a pin to move to it,
	// counted from the start of today in UTC. A rule of update-policy.yaml may state
	// another age for its own pins.
	// +optional
	// +default=3
	releaseAgeDays int,
	// The Go modules that update-policy.yaml's env names as private, laid out as a Go
	// module proxy serves them, so that apply-requirements needs no access to their
	// hosts. One that is not there is fetched from its own host.
	// +optional
	privateModules *dagger.Directory,
	// The groups of update-policy.yaml, each by its groupName, whose pins are to be at one
	// version. Apply reports one whose pins are not.
	// +optional
	oneVersionGroups []string,
	// The groups whose pins need not be at one version, though they are now. Those of a
	// group in neither list stay at one version while they are at one.
	// +optional
	anyVersionGroups []string,
) *Pins {
	return &Pins{
		GitHubToken:      githubToken,
		ReleaseAgeDays:   releaseAgeDays,
		PrivateModules:   privateModules,
		OneVersionGroups: oneVersionGroups,
		AnyVersionGroups: anyVersionGroups,
	}
}
