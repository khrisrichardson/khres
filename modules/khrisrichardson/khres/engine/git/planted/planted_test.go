// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package planted_test

import (
	"slices"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
)

const (
	file = "dir/planted.txt"
	// first and second are what file holds after the first commit, and after the rest.
	first  = "one\n"
	second = "two\n"
	// tag is the tag of the second commit.
	tag = "v1.0.0"
)

// commits returns the commits the tests write: the last changes no file.
func commits() []planted.Commit {
	return []planted.Commit{
		{Message: "feat: plant\n\nA body.\n", Files: map[string]string{file: first}},
		{Message: "fix: change", Files: map[string]string{file: second}, Tag: tag},
		{Message: "chore: change nothing"},
	}
}

// TestWrite checks that a repository holds each commit on the one before, with its
// message and files.
func TestWrite(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	hashes, err := planted.Write(dir, commits()...)
	if err != nil {
		t.Fatal(err)
	}

	repository, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}

	head, err := repository.Head()
	if err != nil {
		t.Fatal(err)
	}

	if got := head.Hash().String(); got != hashes[len(hashes)-1] {
		t.Errorf("HEAD is %s, want the last of %q", got, hashes)
	}

	tagged, err := repository.Tag(tag)
	if err != nil {
		t.Fatal(err)
	}

	if got := tagged.Hash().String(); got != hashes[1] {
		t.Errorf("%s is %s, want the second of %q", tag, got, hashes)
	}

	var parents []plumbing.Hash

	for i, holds := range []string{first, second, second} {
		hash := plumbing.NewHash(hashes[i])

		commit, err := repository.CommitObject(hash)
		if err != nil {
			t.Fatal(err)
		}

		if want := commits()[i].Message; commit.Message != want {
			t.Errorf("commit %d says %q, want %q", i, commit.Message, want)
		}

		if !slices.Equal(commit.ParentHashes, parents) {
			t.Errorf("commit %d has the parents %v, want %v", i, commit.ParentHashes, parents)
		}

		if got := contents(t, commit); got != holds {
			t.Errorf("commit %d holds %q, want %q", i, got, holds)
		}

		parents = []plumbing.Hash{hash}
	}
}

// TestWriteAgain checks that the same commits have the same hashes in another
// repository.
func TestWriteAgain(t *testing.T) {
	t.Parallel()

	hashes, err := planted.Write(t.TempDir(), commits()...)
	if err != nil {
		t.Fatal(err)
	}

	again, err := planted.Write(t.TempDir(), commits()...)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(hashes, again) {
		t.Errorf("the same commits have the hashes %q, then %q", hashes, again)
	}
}

// contents returns what file holds in commit.
func contents(t *testing.T, commit *object.Commit) string {
	t.Helper()

	held, err := commit.File(file)
	if err != nil {
		t.Fatal(err)
	}

	got, err := held.Contents()
	if err != nil {
		t.Fatal(err)
	}

	return got
}
