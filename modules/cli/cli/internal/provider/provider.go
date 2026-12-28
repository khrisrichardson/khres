// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package provider reads the releases of a GitHub repository through GitHub's
// REST API, with pkg/releases.
package provider

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"path"
	"time"

	ghauth "github.com/cli/go-gh/v2/pkg/auth"

	"github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

// timeout bounds the listing of one repository's releases.
const timeout = 2 * time.Minute

// githubHost is the host whose token authenticates the reads.
const githubHost = "github.com"

// Metadata is one release whose asset matches the pattern, and the asset's digest.
type Metadata struct {
	// Tag is the release's tag, the version the policy compares.
	Tag string
	// Prerelease reports a release GitHub marks as a pre-release.
	Prerelease bool
	// Asset is the name of the matching asset.
	Asset string
	// Digest is the sha256 digest GitHub computed of the asset, sha256:<hex>.
	Digest    string // Published is when the release was published.
	Published time.Time
}

// GetMetadata returns the setter values keyed by suffix; each key starts with its
// separator, and the caller prefixes it with the engine name. The setter's bare value is
// tag@digest.
func (m *Metadata) GetMetadata() map[string]string {
	return map[string]string{
		v1alpha1.SuffixTag:    m.Tag,
		v1alpha1.SuffixDigest: m.Digest,
		v1alpha1.SuffixAsset:  m.Asset,
	}
}

// Lister lists the releases of a repository that have the asset.
type Lister interface {
	List(ctx context.Context, r *v1alpha1.GitHubRelease) ([]*Metadata, error)
}

// GitHub lists releases through GitHub's REST API.
type GitHub struct {
	// Client sends the requests, fetch.RetryClient when nil.
	Client *http.Client
	// Token authenticates the reads; when empty, the token GitHub's CLI would use,
	// as go-gh reads it: GH_TOKEN, else GITHUB_TOKEN, else the CLI's stored login.
	// Without one GitHub limits the reads to 60 an hour.
	Token string
}

// List returns every published release of r with exactly one asset that matches r.Asset
// and has a sha256 digest. A release that has no such asset, as for a platform it was not
// built for, is no candidate; one with two matches fails, as the pattern is ambiguous.
func (g *GitHub) List(ctx context.Context, r *v1alpha1.GitHubRelease) ([]*Metadata, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	repo := r.Owner + "/" + r.Repo

	token := g.Token
	if token == "" {
		token, _ = ghauth.TokenForHost(githubHost)
	}

	all, err := releases.List(ctx, cmp.Or(g.Client, fetch.RetryClient), repo, token)
	if err != nil {
		return nil, fmt.Errorf("%s releases: %w", repo, err)
	}

	var list []*Metadata

	for _, rel := range all {
		if rel.Draft {
			continue
		}

		m, ok, err := match(rel, r.Asset)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", repo, rel.TagName, err)
		}

		if ok {
			list = append(list, m)
		}
	}

	if len(list) == 0 {
		return nil, fmt.Errorf("%s has no published release with one asset %s that has a digest",
			repo, r.Asset)
	}

	return list, nil
}

// match returns rel's asset that matches pattern, with ok false when none does or it has
// no sha256 digest, or an error when two do.
func match(rel releases.Release, pattern string) (m *Metadata, ok bool, err error) {
	for _, a := range rel.Assets {
		matched, err := path.Match(pattern, a.Name)
		if err != nil {
			return nil, false, fmt.Errorf("match %s against %q: %w", a.Name, pattern, err)
		}

		if !matched {
			continue
		}

		if m != nil {
			return nil, false, fmt.Errorf("assets %s and %s both match %s", m.Asset, a.Name, pattern)
		}

		m = &Metadata{
			Tag: rel.TagName, Prerelease: rel.Prerelease, Asset: a.Name, Digest: a.Digest,
			Published: rel.PublishedAt,
		}
	}

	return m, m != nil && releases.ValidDigest(m.Digest), nil
}
