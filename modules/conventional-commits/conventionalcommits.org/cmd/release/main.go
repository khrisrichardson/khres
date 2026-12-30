// Package main is a Dagger module that plans the repository's next release from
// its history: whether one is due, its version and its notes.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"strings"

	"dagger.io/dagger/core"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/release/internal/dagger"
)

// Release plans the repository's releases from its history.
type Release struct{}

// planFiles is what Plan reads: the Git history, its tags among it.
var planFiles = declaration.Files{History: true}

// maxCommits bounds the commits since the last release that Plan reads; a
// history with more fails rather than leaving some out of the notes.
const maxCommits = 10000

// Plan is the release HEAD makes after the newest release.
type Plan struct {
	// Version is the release's semantic version, or "" when no commit since
	// the newest release calls for one.
	Version string
	// Notes are the release's notes, in Markdown, or "" when none is due.
	Notes string
	// Commit is HEAD's hash, the commit the release tags.
	Commit string
	// Previous is the newest release's version, or "" when there is none.
	Previous string
}

// Plan returns the release HEAD makes after the newest release, the highest of
// the repository's v<semver> tags, from the commits since it: whether one is
// due, its version and its notes, as package release decides them from their
// Conventional Commits headers, their authors and the paths they change.
//
// With a repository the notes also say how another one pins the release's Dagger modules and
// Go modules, by the commit, and which of the previous release's moved or went.
func (*Release) Plan(
	ctx context.Context,
	ws *dagger.Workspace,
	// The repository's address, as github.com/owner/name.
	// +optional
	repository string,
) (*Plan, error) {
	if repository != "" {
		if err := checkRepository(repository); err != nil {
			return nil, err
		}
	}

	head := planFiles.Git(ws).Head()
	repo := head.AsRepository()

	tags, err := repo.Tags(ctx, dagger.GitRepositoryTagsOpts{Patterns: []string{"refs/tags/v*"}})
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}

	last := newest(tags)

	commits, err := since(ctx, head, last)
	if err != nil {
		return nil, err
	}

	sha, err := head.CommitSHA(ctx)
	if err != nil {
		return nil, err
	}

	version, notes, due, err := release.Plan(last, commits)
	if err != nil {
		return nil, err
	}

	p := &Plan{Version: version, Notes: notes, Commit: sha, Previous: last}
	if !due || repository == "" {
		return p, nil
	}

	var before *core.GitRef
	if last != "" {
		before = repo.Tag(last)
	}

	how, err := pinning(ctx, repository, p, head, before)
	if err != nil {
		return nil, err
	}

	if how != "" {
		p.Notes += "\n" + how
	}

	return p, nil
}

// since returns the commits of head's history since the release last, or all when last is "".
func since(ctx context.Context, head *core.GitRef, last string) ([]release.Commit, error) {
	opts := core.GitRefLogOpts{Limit: maxCommits}
	if last != "" {
		opts.Base = head.AsRepository().Tag(last)
	}

	log, err := head.Log(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("read the history: %w", err)
	}

	if len(log) >= maxCommits {
		return nil, fmt.Errorf("more than %d commits since %q", maxCommits-1, last)
	}

	commits := make([]release.Commit, len(log))
	for i := range log {
		if commits[i], err = commit(ctx, &log[i]); err != nil {
			return nil, err
		}
	}

	return commits, nil
}

// commit returns c as package release reads it: its hash, message and author.
func commit(ctx context.Context, c *dagger.GitCommit) (release.Commit, error) {
	var (
		r   release.Commit
		err error
	)
	if r.SHA, err = c.SHA(ctx); err != nil {
		return r, err
	}

	if r.Message, err = c.Message(ctx); err != nil {
		return r, err
	}

	r.Author, err = c.AuthorName(ctx)

	return r, err
}

// newest returns the highest release version among tags, which may name a tag
// with or without refs/tags/, or "" when none is a release version.
func newest(tags []string) string {
	best := ""

	for _, t := range tags {
		v := strings.TrimPrefix(t, "refs/tags/")
		if !semver.IsValid(v) || semver.Prerelease(v) != "" || semver.Build(v) != "" ||
			semver.Canonical(v) != v {
			continue
		}

		if best == "" || semver.Compare(v, best) > 0 {
			best = v
		}
	}

	return best
}
