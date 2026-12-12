// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/khrisrichardson/khres/toolchains/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/cli/cli/internal/provider"
)

// actionRepo returns the file:// URL of a repository whose one tag, v4.0.0, is
// a commit with defaults.json holding defaults; it skips the test without git,
// which go-git's file:// transport runs.
func actionRepo(t *testing.T, defaults string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found; go-git's file:// transport runs git-upload-pack")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := t.TempDir()
	repo, err := gogit.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "defaults.json"), []byte(defaults), 0o600); err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = wt.Add("defaults.json"); err != nil {
		t.Fatal(err)
	}
	hash, err := wt.Commit("release", &gogit.CommitOptions{Author: &object.Signature{
		Name: "Test", Email: "test@example.invalid", When: time.Unix(0, 0),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.CreateTag("v4.0.0", hash, nil); err != nil {
		t.Fatal(err)
	}
	return "file://" + dir
}

// A following pin keeps only the release its file names at the resolved tag,
// and fails when that release is no candidate or the key holds none.
func TestFollow(t *testing.T) {
	url := actionRepo(t, `{"bundleVersion": "codeql-bundle-v2.27.6"}`)
	candidates := []*provider.Metadata{
		{Tag: "codeql-bundle-v2.27.6"}, {Tag: "codeql-bundle-v2.27.7"},
	}
	f := &v1alpha1.Follows{GitRef: url, File: "defaults.json", Key: "bundleVersion"}
	got, err := follow(nil, f)(t.Context(), candidates)
	if err != nil || len(got) != 1 || got[0].Tag != "codeql-bundle-v2.27.6" {
		t.Fatalf("follow = %v, %v; want codeql-bundle-v2.27.6 alone", got, err)
	}
	if _, err = follow(nil, f)(t.Context(), candidates[1:]); err == nil {
		t.Error("follow kept a release the file does not name")
	}
	missing := &v1alpha1.Follows{GitRef: url, File: "defaults.json", Key: "cliVersion"}
	if _, err = follow(nil, missing)(t.Context(), candidates); err == nil {
		t.Error("follow succeeded for a key the file lacks")
	}
}
