// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"sync"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/go-git/go-git/v5/plumbing/transport/server"
	"github.com/go-git/go-git/v5/storage/memory"
)

// memGitScheme is an in-process git transport served from memory, so the git
// ceiling can be resolved without a network, a git binary or a file system.
const memGitScheme = "memgit"

var (
	// memGitRepos maps endpoint strings to repositories served under memGitScheme.
	memGitRepos = server.MapLoader{}

	// installMemGit registers the memGitScheme transport once per process.
	installMemGit sync.Once
)

// serveGitRepo serves an in-memory repository with one commit tagged with each
// of tags at memgit://repos/<name>.git and returns that URL. Authentication
// comes from an empty environment: no SSH agent, no tokens.
func serveGitRepo(t *testing.T, name string, tags ...string) string {
	t.Helper()

	installMemGit.Do(func() {
		client.InstallProtocol(memGitScheme, server.NewServer(memGitRepos))
	})
	t.Setenv("SSH_AUTH_SOCK", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GITLAB_TOKEN", "")
	t.Setenv("GIT_TOKEN", "")

	st := memory.NewStorage()

	repo, err := gogit.Init(st, memfs.New())
	if err != nil {
		t.Fatalf("git init: %v", err)
	}

	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("worktree: %v", err)
	}

	hash, err := wt.Commit("initial", &gogit.CommitOptions{
		AllowEmptyCommits: true,
		Author:            &object.Signature{Name: "test", Email: "t@example.com", When: time.Now()},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	for _, tag := range tags {
		if _, err = repo.CreateTag(tag, hash, nil); err != nil {
			t.Fatalf("tag %s: %v", tag, err)
		}
	}

	url := memGitScheme + "://repos/" + name + ".git"

	ep, err := transport.NewEndpoint(url)
	if err != nil {
		t.Fatalf("endpoint: %v", err)
	}

	key := ep.String()
	memGitRepos[key] = st

	t.Cleanup(func() { delete(memGitRepos, key) })

	return url
}
