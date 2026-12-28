// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"context"
	"fmt"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/storage/memory"
)

// Commit writes the files of commit, an object ID of the Git repository at url,
// to the empty directory dir, with no Git directory, as the module's build has
// them. It runs no git. Each object is found by the hash of its contents, so the
// files are the commit's, whatever the server sends.
func Commit(ctx context.Context, url, commit, dir string) error {
	if !plumbing.IsHash(commit) {
		return fmt.Errorf("%q is not a commit's object ID", commit)
	}

	repository, err := git.Init(memory.NewStorage(), osfs.New(dir, osfs.WithBoundOS()))
	if err != nil {
		return fmt.Errorf("start a repository in %s: %w", dir, err)
	}

	remote, err := repository.CreateRemote(&config.RemoteConfig{
		Name: git.DefaultRemoteName, URLs: []string{url},
	})
	if err != nil {
		return fmt.Errorf("name the remote: %w", err)
	}

	err = remote.FetchContext(ctx, &git.FetchOptions{
		RefSpecs: []config.RefSpec{config.RefSpec(commit + ":refs/heads/pinned")},
		Depth:    1,
		Tags:     git.NoTags,
	})
	if err != nil {
		return fmt.Errorf("fetch %s from %s: %w", commit, url, err)
	}

	files, err := repository.Worktree()
	if err != nil {
		return fmt.Errorf("open the worktree: %w", err)
	}

	err = files.Checkout(&git.CheckoutOptions{Hash: plumbing.NewHash(commit)})
	if err != nil {
		return fmt.Errorf("check out %s: %w", commit, err)
	}

	return nil
}
