// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/memory"

	core "github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// githubAPI is GitHub's REST API root.
const githubAPI = "https://api.github.com"

// maxRelease bounds a release read: one release with its assets.
const maxRelease = 4 << 20

// Dater dates the references of a Git repository, for the release-age floor.
type Dater interface {
	// Released returns when ref was published.
	Released(ctx context.Context, ref *plumbing.Reference) (time.Time, error)
	// Before returns the newest commit of the branch ref, along its first parents,
	// committed by cutoff, as a reference under the branch's name, and the commits it
	// passed over, by hash, with their commit times. It returns
	// ktransform.ErrNoneOldEnough when no commit was.
	Before(ctx context.Context, ref *plumbing.Reference, cutoff time.Time) (
		*plumbing.Reference, map[string]time.Time, error)
}

// RemoteDater is the Dater that reads a live remote.
type RemoteDater struct {
	URL  string
	Auth transport.AuthMethod
	// Token authenticates GitHub API reads; Client sends them, core.RetryClient
	// when nil.
	Token  string
	Client *http.Client
}

// Released returns when ref was published: for a tag of a github.com repository
// with a GitHub release, the release's publication time; otherwise the annotated
// tag's tagger time, else its commit's committer time. A tagger or committer
// writes their own times, so these can be forged; a GitHub release's is GitHub's.
func (d *RemoteDater) Released(ctx context.Context, ref *plumbing.Reference) (time.Time, error) {
	if ref.Name().IsTag() {
		if repo, ok := githubRepo(d.URL); ok {
			at, err := d.published(ctx, repo, ref.Name().Short())
			if err != nil || !at.IsZero() {
				return at, err
			}
		}
	}

	repo, err := d.fetch(ctx, ref.Name(), 1)
	if err != nil {
		return time.Time{}, err
	}

	stored, err := repo.Reference(ref.Name(), false)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: %w", ref.Name().Short(), err)
	}

	if tag, tagErr := repo.TagObject(stored.Hash()); tagErr == nil {
		return tag.Tagger.When, d.listedAt(ref, tag.Target)
	}

	commit, err := repo.CommitObject(stored.Hash())
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: %w", ref.Name().Short(), err)
	}

	return commit.Committer.When, d.listedAt(ref, commit.Hash)
}

// Before implements Dater. It fetches the branch's head alone and, only when that
// was committed after cutoff, the branch's history.
func (d *RemoteDater) Before(
	ctx context.Context, ref *plumbing.Reference, cutoff time.Time,
) (*plumbing.Reference, map[string]time.Time, error) {
	passed := map[string]time.Time{}

	for _, depth := range []int{1, 0} {
		repo, err := d.fetch(ctx, ref.Name(), depth)
		if err != nil {
			return nil, nil, err
		}

		commit, err := repo.CommitObject(ref.Hash())
		if err != nil {
			return nil, nil, fmt.Errorf("%s at %s: %w", ref.Name().Short(), ref.Hash(), err)
		}

		for {
			if ktransform.PublishedBy(commit.Committer.When, cutoff) {
				return plumbing.NewHashReference(ref.Name(), commit.Hash), passed, nil
			}

			passed[commit.Hash.String()] = commit.Committer.When
			if commit.NumParents() == 0 {
				return nil, passed, ktransform.ErrNoneOldEnough
			}

			if commit, err = commit.Parent(0); err != nil {
				break // past a shallow fetch's history: fetch it all
			}
		}
	}

	return nil, passed, fmt.Errorf("%s: the history behind %s is missing",
		ref.Name().Short(), ref.Hash())
}

// fetch fetches the reference name into memory, depth commits of it, or all of
// them at zero.
func (d *RemoteDater) fetch(
	ctx context.Context, name plumbing.ReferenceName, depth int,
) (*gogit.Repository, error) {
	repo, err := gogit.Init(memory.NewStorage(), nil)
	if err != nil {
		return nil, fmt.Errorf("start a repository in memory: %w", err)
	}

	remote, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{d.URL}})
	if err != nil {
		return nil, fmt.Errorf("name the remote: %w", err)
	}

	err = remote.FetchContext(ctx, &gogit.FetchOptions{
		RefSpecs: []config.RefSpec{config.RefSpec("+" + name + ":" + name)},
		Depth:    depth, Auth: d.Auth, Tags: gogit.NoTags,
	})
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", name.Short(), err)
	}

	return repo, nil
}

// listedAt fails when ref, as listed, names a commit other than commit: a tag
// moved since, whose time is not the listed one's.
func (*RemoteDater) listedAt(ref *plumbing.Reference, commit plumbing.Hash) error {
	if ref.Hash() != commit {
		return fmt.Errorf("%s names %s, not %s, which it was listed at",
			ref.Name().Short(), commit, ref.Hash())
	}

	return nil
}

// published returns when the GitHub release of tag in repo, owner/name, was
// published, the zero time when tag has none.
func (d *RemoteDater) published(ctx context.Context, repo, tag string) (time.Time, error) {
	header := http.Header{"Accept": {"application/vnd.github+json"}}
	if d.Token != "" {
		header.Set("Authorization", "Bearer "+d.Token)
	}

	address := githubAPI + "/repos/" + repo + "/releases/tags/" + url.PathEscape(tag)

	body, _, err := core.Get(ctx, d.Client, address, header, maxRelease)
	if errors.Is(err, core.ErrNotFound) {
		return time.Time{}, nil
	}

	if err != nil {
		return time.Time{}, err
	}

	var release struct {
		PublishedAt time.Time `json:"published_at"`
	}
	if err = json.Unmarshal(body, &release); err != nil {
		return time.Time{}, fmt.Errorf("parse %s: %w", address, err)
	}

	return release.PublishedAt, nil
}

// githubRepo returns the owner/name of a github.com repository URL.
func githubRepo(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return "", false
	}

	repo := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	if strings.Count(repo, "/") != 1 {
		return "", false
	}

	return repo, true
}
