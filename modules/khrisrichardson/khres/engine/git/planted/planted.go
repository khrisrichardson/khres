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
	"github.com/go-git/go-git/v5/plumbing"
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
	// Merges is how many commits, those right before it, the commit merges into the
	// one before them, or 0 when it is no merge.
	Merges int
}

// Write makes dir, an empty directory, a repository of commits, each on the one
// before, checked out at the last, and returns the hash of each. It fails on a merge of
// more commits than there are after the first.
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
	hashes := make([]plumbing.Hash, len(commits))

	for i, c := range commits {
		parents, err := parentsOf(c, hashes[:i])
		if err != nil {
			return nil, err
		}

		for name, contents := range c.Files {
			err = add(tree, dir, name, contents)
			if err != nil {
				return nil, err
			}
		}

		hashes[i], err = tree.Commit(c.Message, &git.CommitOptions{
			Author: author, Committer: author, AllowEmptyCommits: true, Parents: parents,
		})
		if err != nil {
			return nil, fmt.Errorf("commit %q: %w", c.Message, err)
		}

		if c.Tag != "" {
			if _, err := repository.CreateTag(c.Tag, hashes[i], nil); err != nil {
				return nil, fmt.Errorf("tag %q as %s: %w", c.Message, c.Tag, err)
			}
		}
	}

	written := make([]string, len(hashes))
	for i, hash := range hashes {
		written[i] = hash.String()
	}

	return written, nil
}

// parentsOf returns the parents of c, which follows the commits of the hashes before: the
// last, and of a merge the one it merges into, first. It returns none for the first.
func parentsOf(c Commit, before []plumbing.Hash) ([]plumbing.Hash, error) {
	last := len(before) - 1

	switch {
	case c.Merges > max(last, 0):
		return nil, fmt.Errorf("commit %q merges %d commits, of the %d before it",
			c.Message, c.Merges, len(before))
	case last < 0:
		return nil, nil
	case c.Merges > 0:
		return []plumbing.Hash{before[last-c.Merges], before[last]}, nil
	}

	return []plumbing.Hash{before[last]}, nil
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
