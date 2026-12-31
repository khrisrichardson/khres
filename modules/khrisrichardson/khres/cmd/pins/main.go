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
	DockerConfig *dagger.Secret

	// +private
	Npmrc *dagger.Secret

	// +private
	GitCredentials *dagger.Secret

	// +private
	RegistryCertificates *dagger.Directory

	// +private
	PrivateModules *dagger.Directory

	// +private
	OneVersionGroups []string

	// +private
	AnyVersionGroups []string

	// +private
	Clients []string
}

// New takes the credentials that lookups may need, and what moves the pins.
func New(
	// GitHub token for GitHub's API, which limits unauthenticated reads to 60 an
	// hour: the lookups ask it for releases, and apply for the digests of their files.
	// +optional
	githubToken *dagger.Secret,
	// A Docker configuration, the config.json docker login writes, with the login to
	// each image registry that wants one, or that allows more with one, as Docker Hub does.
	// The lookups and apply log in with it, each registry with its own login alone. Its
	// logins must be in the file: one that a credential helper keeps can't be read here.
	// +optional
	dockerConfig *dagger.Secret,
	// An .npmrc with the token of each npm registry that wants one, as npm writes it:
	// //npm.example.com/:_authToken=. The lookups, apply and advisories ask with it, each
	// registry with its own token alone. A package whose marker names another registry than
	// npm's is looked up there with a token, and nowhere without one. Nothing else of the
	// file is read. The token must be in it: a variable is not set here.
	// +optional
	npmrc *dagger.Secret,
	// The logins to the Git servers that want one, as git's credential store writes them: a
	// line of https://user:token@git.example.com for each server. The lookups and apply log
	// in with it to read a repository that wants a login, each server with its own alone. A
	// repository that redirects to another server is refused.
	// +optional
	gitCredentials *dagger.Secret,
	// The root certificates of the registries whose own no public authority signed, laid
	// out as Docker's certs.d: a folder for each host, with its port if it has one, as
	// registry.example.com:5000/ca.crt. The lookups and apply trust each for its host alone,
	// beside the public ones. A registry that has another host issue its tokens needs a
	// folder for that host too. Neither a client's certificate nor a Git server's root is
	// supported.
	// +optional
	registryCertificates *dagger.Directory,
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
	// The Go modules to keep at or behind the server they talk to, a statement for each
	// server, of words with spaces between: each client, as
	// pkg:golang/example.com/client@{{major}}.{{minor}}, whose version is made of the
	// server's; the server's purl; and the files that pin it, where others do too. A
	// pattern may name several clients, and !pkg:golang/example.com/client/other leaves one
	// out.
	// +optional
	clients []string,
) *Pins {
	return &Pins{
		GitHubToken:          githubToken,
		DockerConfig:         dockerConfig,
		Npmrc:                npmrc,
		GitCredentials:       gitCredentials,
		RegistryCertificates: registryCertificates,
		PrivateModules:       privateModules,
		OneVersionGroups:     oneVersionGroups,
		AnyVersionGroups:     anyVersionGroups,
		Clients:              clients,
	}
}
