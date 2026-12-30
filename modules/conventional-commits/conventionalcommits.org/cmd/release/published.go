// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"

	"dagger/release/internal/dagger"
)

// Published is a release that a GitHub repository has published.
type Published struct {
	// Version is the Git tag it was made at.
	Version string
	// Files are what it carries, each as its name, an @ and its sha256 digest, as GitHub
	// gives it.
	Files []string
}

// Published returns the releases that a GitHub repository has published, from the newest.
//
// A draft is left out. It fails for a release with a file that GitHub gives no digest of. It
// runs once a session, since a release may be made with no change here.
// +cache="session"
func (*Release) Published(
	ctx context.Context,
	// The GitHub repository, as owner/name.
	repository string,
	// A GitHub token to read the releases with. Without one GitHub limits how often an
	// address may ask.
	// +optional
	token *dagger.Secret,
) ([]Published, error) {
	plain, err := plaintext(ctx, token)
	if err != nil {
		return nil, err
	}

	listed, err := releases.List(ctx, nil, repository, plain)
	if err != nil {
		return nil, fmt.Errorf("list the releases of %s: %w", repository, err)
	}

	return published(listed)
}

// published returns those of listed that are no draft.
func published(listed []releases.Release) ([]Published, error) {
	var all []Published

	for i := range listed {
		if listed[i].Draft {
			continue
		}

		one := Published{Version: listed[i].TagName}

		for _, file := range listed[i].Assets {
			if !releases.ValidDigest(file.Digest) {
				return nil, fmt.Errorf("%s of %s: GitHub gives no digest of it", file.Name, one.Version)
			}

			one.Files = append(one.Files, file.Name+"@"+file.Digest)
		}

		all = append(all, one)
	}

	return all, nil
}

// Statements returns what GitHub signed about the releases that a repository made from a commit.
//
// GitHub signs one statement of each immutable release. It names the release's tag, its
// commit and its files. Each is returned as a Sigstore bundle, in JSON, and verified by
// nothing here: it is for its caller to verify. There is none of a commit that no immutable
// release was made from. It runs once a session, as published does.
// +cache="session"
func (*Release) Statements(
	ctx context.Context,
	// The GitHub repository, as owner/name.
	repository string,
	// The commit, by its full hash.
	commit string,
	// A GitHub token to read them with. Without one GitHub limits how often an address may
	// ask.
	// +optional
	token *dagger.Secret,
) ([]string, error) {
	plain, err := plaintext(ctx, token)
	if err != nil {
		return nil, err
	}

	bundles, err := releases.Statements(ctx, nil, repository, commit, plain)
	if err != nil {
		return nil, fmt.Errorf("read what GitHub signed about %s: %w", commit, err)
	}

	return bundles, nil
}

// plaintext returns what token holds, or nothing without one.
func plaintext(ctx context.Context, token *dagger.Secret) (string, error) {
	if token == nil {
		return "", nil
	}

	plain, err := token.Plaintext(ctx)
	if err != nil {
		return "", fmt.Errorf("read the GitHub token: %w", err)
	}

	return plain, nil
}
