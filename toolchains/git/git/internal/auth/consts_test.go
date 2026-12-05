// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package auth

// Shared fixture values for the auth tests.
const (
	// The names of environment variables, not credentials.
	envGHToken     = "GH_TOKEN"
	envGitHubToken = "GITHUB_TOKEN" //nolint:gosec // G101: an environment variable name
	envGitLabToken = "GITLAB_TOKEN"
	envGitToken    = "GIT_TOKEN"

	cliGH   = "gh"
	cliGLab = "glab"

	userGitHub = "x-access-token"
	userGitLab = "oauth2"

	tokGeneric   = "generic"
	tokGHEnv     = "gh-token"
	tokUnused    = "unused"
	tokGitHubEnv = "gh-env-token"
	tokGitLabEnv = "gl-env-token"

	urlGitHubRepo = "https://github.com/o/r"

	keyRSA   = "id_rsa"
	keyECDSA = "id_ecdsa"
	// keyValid marks a key file the test fills with a freshly generated key.
	keyValid = "valid"
)
