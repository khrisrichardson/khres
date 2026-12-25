// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package checkout

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/storage/memory"
)

// Tag returns the tree of the commit that tag names in the Git repository at url,
// as Commit does of a checkout's. It fetches that commit alone, and keeps nothing on
// the host. A tag names what the repository says it does, which can change.
func Tag(ctx context.Context, url, tag string) (fs.FS, error) {
	repository, err := git.Init(memory.NewStorage(), nil)
	if err != nil {
		return nil, fmt.Errorf("make a repository to fetch to: %w", err)
	}

	remote, err := repository.CreateRemote(&config.RemoteConfig{
		Name: git.DefaultRemoteName, URLs: []string{url},
	})
	if err != nil {
		return nil, fmt.Errorf("name the repository %s: %w", url, err)
	}

	name := plumbing.NewTagReferenceName(tag)

	err = remote.FetchContext(ctx, &git.FetchOptions{
		RefSpecs: []config.RefSpec{config.RefSpec(name + ":" + name)},
		Depth:    1,
		Tags:     git.NoTags,
	})
	if err != nil {
		return nil, fmt.Errorf("fetch the tag %q of %s: %w", tag, url, err)
	}

	return (&Checkout{repository: repository}).Commit(name.String())
}
