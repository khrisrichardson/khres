// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package auth resolves Git credentials from the environment and local CLI helpers.
package auth

import (
	"cmp"
	"context"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

// The hosts it has tokens for, matched exactly, so no token reaches a host whose
// name only contains one of them, such as github.com.example.net.
const (
	hostGitHub = "github.com"
	hostGitLab = "gitlab.com"
)

// ResolveGitAuth returns the credentials go-git sends to gitURL, of the kind its
// protocol takes: go-git refuses any other, even where a repository is public. An SSH
// address gets SSH's, an HTTPS one its host's token, and any other gets none, so no
// token crosses the network in the clear.
func ResolveGitAuth(ctx context.Context, gitURL string) transport.AuthMethod {
	endpoint, err := transport.NewEndpoint(gitURL)
	if err != nil {
		return nil
	}

	switch endpoint.Protocol {
	case "ssh":
		return DefaultSSHAuth()
	case "https":
		return tokenAuth(ctx, strings.ToLower(endpoint.Host))
	default:
		return nil
	}
}

// tokenAuth returns host's token, nil when there is none. For github.com it tries the
// token GitHub's CLI would use, GH_TOKEN, GITHUB_TOKEN or its stored login, then
// GIT_TOKEN; for gitlab.com, GITLAB_TOKEN, then GIT_TOKEN, then the glab CLI.
func tokenAuth(ctx context.Context, host string) transport.AuthMethod {
	genericToken := os.Getenv("GIT_TOKEN")

	switch host {
	case hostGitHub:
		if t := cmp.Or(githubToken(host), genericToken); t != "" {
			return &http.BasicAuth{Username: "x-access-token", Password: t}
		}
	case hostGitLab:
		if t := cmp.Or(os.Getenv("GITLAB_TOKEN"), genericToken); t != "" {
			return &http.BasicAuth{Username: "oauth2", Password: t}
		}
	}

	if helperAuth, err := GetAuthFromHelper(ctx, host); err == nil && helperAuth != nil {
		return helperAuth
	}

	return nil
}

// GitHubToken returns the token ResolveGitAuth would send to github.com, "" when
// there is none, for GitHub's REST API.
func GitHubToken() string {
	return cmp.Or(githubToken(hostGitHub), os.Getenv("GIT_TOKEN"))
}

// DefaultSSHAuth returns SSH auth from the local agent, else from a default key in ~/.ssh,
// else nil.
func DefaultSSHAuth() transport.AuthMethod {
	if agentAuth, err := ssh.NewSSHAgentAuth("git"); err == nil {
		return agentAuth
	}

	currUser, err := user.Current()
	if err != nil {
		return nil
	}

	return discoverSSHAuth(currUser.HomeDir)
}

// discoverSSHAuth returns auth from the first default private key in homeDir/.ssh that loads.
func discoverSSHAuth(homeDir string) transport.AuthMethod {
	keys := []string{"id_rsa", "id_ed25519", "id_ecdsa"}
	for _, k := range keys {
		path := filepath.Join(homeDir, ".ssh", k)

		if _, err := os.Stat(path); err != nil {
			continue
		}

		if auth, err := ssh.NewPublicKeysFromFile("git", path, ""); err == nil {
			return auth
		}
	}

	return nil
}
