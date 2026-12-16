// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

func TestDiscoverSSHAuth_MissingDirectory(t *testing.T) {
	tempDir := t.TempDir()
	// discoverSSHAuth is internal and takes the homeDir directly
	auth := discoverSSHAuth(tempDir)
	if auth != nil {
		t.Errorf("expected nil auth for missing .ssh directory, got %v", auth)
	}
}

func TestDiscoverSSHAuth_EmptySSHDirectory(t *testing.T) {
	tempDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(tempDir, ".ssh"), 0o700); err != nil {
		t.Fatalf("failed to setup test dir: %v", err)
	}

	auth := discoverSSHAuth(tempDir)
	if auth != nil {
		t.Errorf("expected nil auth for empty .ssh directory, got %v", auth)
	}
}

func TestResolveGitAuth_GitHubToken(t *testing.T) {
	clearTokens(t)
	t.Setenv(envGitHubToken, "ghp_test123")

	ctx := context.Background()

	auth := ResolveGitAuth(ctx, "https://github.com/org/repo.git")

	basic, ok := auth.(*http.BasicAuth)
	if !ok {
		t.Fatalf("expected *http.BasicAuth, got %T", auth)
	}

	if basic.Username != userGitHub {
		t.Errorf("expected username 'x-access-token', got %q", basic.Username)
	}

	if basic.Password != "ghp_test123" {
		t.Error("expected the password from GITHUB_TOKEN (value not printed)")
	}
}

func TestResolveGitAuth_GitLabToken(t *testing.T) {
	clearTokens(t)
	t.Setenv(envGitLabToken, "glpat-test456")

	ctx := context.Background()

	auth := ResolveGitAuth(ctx, "https://gitlab.com/org/repo.git")

	basic, ok := auth.(*http.BasicAuth)
	if !ok {
		t.Fatalf("expected *http.BasicAuth, got %T", auth)
	}

	if basic.Username != userGitLab {
		t.Errorf("expected username 'oauth2', got %q", basic.Username)
	}

	if basic.Password != "glpat-test456" {
		t.Error("expected the password from GITLAB_TOKEN (value not printed)")
	}
}

// The login GitHub's CLI stored is GitHub's token when no variable gives one.
func TestResolveGitAuth_GitHubCLILogin(t *testing.T) {
	clearTokens(t)

	orig := githubToken

	t.Cleanup(func() { githubToken = orig })

	githubToken = func(host string) string {
		if host == hostGitHub {
			return "gho_mock_token"
		}

		return ""
	}
	calls := stubHelper(t, nil)

	auth := ResolveGitAuth(context.Background(), "https://github.com")

	basic, ok := auth.(*http.BasicAuth)
	if !ok {
		t.Fatalf("expected *http.BasicAuth from the gh login, got %T", auth)
	}

	if basic.Username != userGitHub || basic.Password != "gho_mock_token" {
		t.Error("expected the gh login's token (value not printed)")
	}

	if len(*calls) != 0 {
		t.Errorf("ran helpers %v, want none for GitHub", *calls)
	}
}

func TestResolveGitAuth_GITTokenFallback(t *testing.T) {
	// Unset host-specific tokens so the caller's real ones cannot win
	// (t.Setenv registers a cleanup that restores them afterwards).
	clearTokens(t)
	t.Setenv(envGitToken, "generic-token")

	ctx := context.Background()

	urls := []string{
		"https://github.com/org/repo.git",
		"https://gitlab.com/org/repo.git",
	}

	for _, u := range urls {
		auth := ResolveGitAuth(ctx, u)

		basic, ok := auth.(*http.BasicAuth)
		if !ok {
			t.Fatalf("url %s: expected *http.BasicAuth, got %T", u, auth)
		}

		if basic.Password != "generic-token" {
			t.Errorf("url %s: expected the GIT_TOKEN value, got a different token (not printed)", u)
		}
	}
}

func TestResolveGitAuth_UnparsableURL_NoCrash(t *testing.T) {
	// Use a fake agent so the SSH fallback never reads the real agent or ~/.ssh.
	fakeAgent(t)

	ctx := context.Background()
	// Should fall back to DefaultSSHAuth without crashing
	auth := ResolveGitAuth(ctx, ":::not-a-url")
	if _, ok := auth.(*ssh.PublicKeysCallback); !ok {
		t.Fatalf("expected SSH agent auth fallback, got %T", auth)
	}
}
