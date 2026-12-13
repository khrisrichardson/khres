// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package gittest builds throwaway Git repositories for this module's tests,
// served through go-git's file:// transport, so a test of tag and branch
// resolution needs no network.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/require"
)

// fileMode is the permission of a committed file: only the test's own user reads it.
const fileMode = 0o600

// Repo is a throwaway Git repository on disk, served through the file:// transport.
type Repo struct {
	t    *testing.T
	dir  string
	repo *gogit.Repository
}

// Hermetic isolates the git binary that go-git's file:// transport runs
// (git-upload-pack) from the user's configuration and credentials.
func Hermetic(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found; go-git's file:// transport runs git-upload-pack")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("SSH_AUTH_SOCK", "")
}

// New returns an empty repository, with git isolated from the user's
// configuration and credentials; it skips the test when git is not installed.
func New(t *testing.T) *Repo {
	t.Helper()
	Hermetic(t)
	dir := t.TempDir()
	repo, err := gogit.PlainInit(dir, false)
	require.NoError(t, err)

	return &Repo{t: t, dir: dir, repo: repo}
}

// URL returns the file:// URL of the repository.
func (r *Repo) URL() string {
	return "file://" + r.dir
}

func signature() *object.Signature {
	return &object.Signature{
		Name:  "Test",
		Email: "test@example.invalid",
		When:  time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC),
	}
}

// Commit writes a file with content and commits it, returning the commit hash.
func (r *Repo) Commit(content string) plumbing.Hash {
	r.t.Helper()

	return r.CommitAt(content, signature().When)
}

// CommitAt is Commit, committed at when.
func (r *Repo) CommitAt(content string, when time.Time) plumbing.Hash {
	r.t.Helper()
	wt, err := r.repo.Worktree()
	require.NoError(r.t, err)
	require.NoError(r.t, os.WriteFile(filepath.Join(r.dir, "file.txt"), []byte(content), fileMode))

	_, err = wt.Add("file.txt")
	require.NoError(r.t, err)

	sig := signature()
	sig.When = when
	hash, err := wt.Commit(content, &gogit.CommitOptions{Author: sig})
	require.NoError(r.t, err)

	return hash
}

// LightweightTag creates a lightweight tag on hash.
func (r *Repo) LightweightTag(name string, hash plumbing.Hash) {
	r.t.Helper()
	_, err := r.repo.CreateTag(name, hash, nil)
	require.NoError(r.t, err)
}

// AnnotatedTag creates an annotated tag on hash and returns the tag object's hash.
func (r *Repo) AnnotatedTag(name string, hash plumbing.Hash) plumbing.Hash {
	r.t.Helper()

	return r.AnnotatedTagAt(name, hash, signature().When)
}

// AnnotatedTagAt is AnnotatedTag, tagged at when.
func (r *Repo) AnnotatedTagAt(name string, hash plumbing.Hash, when time.Time) plumbing.Hash {
	r.t.Helper()

	tagger := signature()
	tagger.When = when
	ref, err := r.repo.CreateTag(name, hash, &gogit.CreateTagOptions{
		Message: "release " + name,
		Tagger:  tagger,
	})
	require.NoError(r.t, err)

	return ref.Hash()
}

// Branch creates a branch on hash.
func (r *Repo) Branch(name string, hash plumbing.Hash) {
	r.t.Helper()

	ref := plumbing.NewHashReference(plumbing.NewBranchReferenceName(name), hash)
	require.NoError(r.t, r.repo.Storer.SetReference(ref))
}
