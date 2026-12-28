// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package planted writes a small Git repository, for a check that reads commits to
// be run on ones made for it.
//
// Its commits are the same each time, hash and all, so a control can name one, and
// Dagger keeps what a check made of it.
//
// It rests on nothing else here.
package planted

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

const (
	// dirMode and fileMode are the modes of what a commit writes.
	dirMode  = 0o750
	fileMode = 0o600
)

// Commit is one commit to write.
type Commit struct {
	// Message is the commit's message, whole.
	Message string
	// Files are the contents of each file the commit adds or changes, by its path in
	// the repository.
	Files map[string]string
	// Tag is a tag of the commit, or empty for none.
	Tag string
}

// Write makes dir, an empty directory, a repository of commits, each on the one
// before, checked out at the last, and returns the hash of each.
func Write(dir string, commits ...Commit) ([]string, error) {
	repository, err := git.PlainInit(dir, false)
	if err != nil {
		return nil, fmt.Errorf("make the repository: %w", err)
	}

	tree, err := repository.Worktree()
	if err != nil {
		return nil, fmt.Errorf("open the repository's files: %w", err)
	}

	author := &object.Signature{
		Name: "Planted", Email: "planted@example.com",
		When: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
	hashes := make([]string, len(commits))

	for i, c := range commits {
		for name, contents := range c.Files {
			if err := add(tree, dir, name, contents); err != nil {
				return nil, err
			}
		}

		hash, err := tree.Commit(c.Message, &git.CommitOptions{
			Author: author, Committer: author, AllowEmptyCommits: true,
		})
		if err != nil {
			return nil, fmt.Errorf("commit %q: %w", c.Message, err)
		}

		if c.Tag != "" {
			if _, err := repository.CreateTag(c.Tag, hash, nil); err != nil {
				return nil, fmt.Errorf("tag %q as %s: %w", c.Message, c.Tag, err)
			}
		}

		hashes[i] = hash.String()
	}

	return hashes, nil
}

// add writes contents at name in dir, whose files are tree's, for its next commit.
func add(tree *git.Worktree, dir, name, contents string) error {
	at := filepath.Join(dir, filepath.FromSlash(name))

	if err := os.MkdirAll(filepath.Dir(at), dirMode); err != nil {
		return fmt.Errorf("make the directory of %s: %w", name, err)
	}

	if err := os.WriteFile(at, []byte(contents), fileMode); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}

	if _, err := tree.Add(name); err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return nil
}
