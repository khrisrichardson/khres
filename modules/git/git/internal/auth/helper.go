// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	ghauth "github.com/cli/go-gh/v2/pkg/auth"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
)

// helperTimeout bounds each CLI helper invocation.
const helperTimeout = 5 * time.Second

// GetAuthFromHelper returns a token from the glab CLI for gitlab.com, matched exactly, or nil
// if none. The gh CLI's login is read through its library instead, by githubToken.
//
//nolint:nilnil // callers treat (nil, nil) as "no credentials found".
func GetAuthFromHelper(ctx context.Context, host string) (*http.BasicAuth, error) {
	ctx, cancel := context.WithTimeout(ctx, helperTimeout)
	defer cancel()

	if host == hostGitLab {
		if token, err := runHelper(ctx, "glab", "auth", "token"); err == nil {
			return &http.BasicAuth{Username: "oauth2", Password: token}, nil
		}
	}

	return nil, nil
}

// githubToken returns the token for host that GitHub's CLI would use, as go-gh reads it:
// GH_TOKEN, else GITHUB_TOKEN, else the CLI's stored login. It is "" when there is none.
var githubToken = func(host string) string {
	token, _ := ghauth.TokenForHost(host)

	return token
}

var runHelper = func(ctx context.Context, name string, args ...string) (string, error) {
	//nolint:gosec // G204: name is chosen by internal callers only, and runs without a shell.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = os.Stderr

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("run %s: %w", name, err)
	}

	return strings.TrimSpace(string(out)), nil
}
