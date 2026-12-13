// Package main is a Dagger module that plans the workspace's next release from
// its history: whether one is due, its version and its notes.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/toolchains/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/release/internal/dagger"
)

// Release plans the workspace's releases from its history.
type Release struct{}

// planFiles is what Plan reads: the Git history, its tags among it.
var planFiles = workspace.Files{History: true}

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
// the workspace's v<semver> tags, from the commits since it: whether one is
// due, its version and its notes, as package release decides them from their
// Conventional Commits headers, their authors and the paths they change.
func (*Release) Plan(ctx context.Context, ws *dagger.Workspace) (*Plan, error) {
	head := planFiles.Git(ws).Head()
	repo := head.AsRepository()

	tags, err := repo.Tags(ctx, dagger.GitRepositoryTagsOpts{Patterns: []string{"refs/tags/v*"}})
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}

	last := newest(tags)

	opts := dagger.GitRefLogOpts{Limit: maxCommits}
	if last != "" {
		opts.Base = repo.Tag(last)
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

	sha, err := head.CommitSHA(ctx)
	if err != nil {
		return nil, err
	}

	layout, err := layoutOf(ctx, head.Tree())
	if err != nil {
		return nil, err
	}

	version, notes, _, err := release.Plan(last, commits, layout)
	if err != nil {
		return nil, err
	}

	return &Plan{Version: version, Notes: notes, Commit: sha, Previous: last}, nil
}

// commit returns c as package release reads it: its hash, message and author,
// and the files it adds, modifies or removes, against its first parent.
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

	if r.Author, err = c.AuthorName(ctx); err != nil {
		return r, err
	}

	changes := c.Changes()
	for _, list := range []func(context.Context) ([]string, error){
		changes.AddedPaths, changes.ModifiedPaths, changes.RemovedPaths,
	} {
		paths, listErr := list(ctx)
		if listErr != nil {
			return r, fmt.Errorf("list the paths %s changes: %w", r.SHA, listErr)
		}

		for _, p := range paths {
			if !strings.HasSuffix(p, "/") {
				r.Paths = append(r.Paths, p)
			}
		}
	}

	return r, nil
}

// pinTransformerAPIs are the Go files of the Transformer APIs in a tree: a
// toolchain that has one is a pin transformer, and its cmd/transform the KRM
// function that implements it.
const pinTransformerAPIs = "toolchains/*/*/api/*/*.go"

// layoutOf returns the layout of tree that a change's area is read against.
func layoutOf(ctx context.Context, tree *dagger.Directory) (release.Layout, error) {
	files, err := tree.Glob(ctx, pinTransformerAPIs)
	if err != nil {
		return release.Layout{}, fmt.Errorf("find the pin transformers: %w", err)
	}

	var l release.Layout

	for _, f := range files {
		parts := strings.Split(f, "/")
		if p := parts[1] + "/" + parts[2]; !slices.Contains(l.PinTransformers, p) {
			l.PinTransformers = append(l.PinTransformers, p)
		}
	}

	return l, nil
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
