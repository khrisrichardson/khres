// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/install"
)

// gitIn runs git with args in dir, with no configuration of the host's, and
// returns what it prints.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()

	//nolint:gosec // test helper: runs the git binary on a temporary repository
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir

	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

// TestCommit checks that the files are those of the commit asked for, which no
// branch or tag need name, that no Git directory comes with them, and that a
// commit the repository does not have, or a branch, is refused.
func TestCommit(t *testing.T) {
	const file = "a.txt"

	from := t.TempDir()
	gitIn(t, from, "init", "--quiet")
	// As GitHub serves them: any commit, by its ID.
	gitIn(t, from, "config", "uploadpack.allowAnySHA1InWant", "true")

	history := []string{"first", "second", "third"}
	commits := make([]string, 0, len(history))

	for _, contents := range history {
		err := write(from, map[string]string{file: contents})
		if err != nil {
			t.Fatal(err)
		}

		gitIn(t, from, "add", file)
		gitIn(t, from, "commit", "--quiet", "--message", contents)
		commits = append(commits, gitIn(t, from, "rev-parse", "HEAD"))
	}

	dir := t.TempDir()

	err := install.Commit(t.Context(), from, commits[1], dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // G304: under t.TempDir
	if err != nil || string(got) != "second" {
		t.Errorf("%s holds %q, %v; want the second commit's", file, got, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("the source holds %v, %v; want %s alone", entries, err, file)
	}

	for _, commit := range []string{strings.Repeat("a", len(commits[0])), "HEAD", "master", ""} {
		if err := install.Commit(t.Context(), from, commit, t.TempDir()); err == nil {
			t.Errorf("Commit(%q) fetched something, want an error", commit)
		}
	}
}
