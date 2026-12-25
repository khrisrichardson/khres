// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestLogOptions(t *testing.T) {
	for name, tc := range map[string]struct {
		parents []string
		want    string
	}{
		"a root commit": {nil, "--full-history --diff-filter=tuxdb --max-count=1 h"},
		"a commit":      {[]string{"p"}, "--full-history --diff-filter=tuxdb p..h"},
		"a merge":       {[]string{"p", "q"}, "--full-history --diff-filter=tuxdb p..h"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := logOptions("h", tc.parents); got != tc.want {
				t.Errorf("logOptions = %q, want %q", got, tc.want)
			}
		})
	}
}

// repository is a Git repository in a temporary directory, with no
// configuration of the user's.
type repository struct {
	t   *testing.T
	dir string
}

func newRepository(t *testing.T) *repository {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")

	r := &repository{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")

	return r
}

// git runs git with args in the repository and returns its output.
func (r *repository) git(args ...string) string {
	r.t.Helper()
	//nolint:gosec // test helper: runs the git binary on a temporary repository
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = r.dir

	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}

	return string(out)
}

// commit writes contents to file, or removes it when contents is empty, and
// commits the change.
func (r *repository) commit(file, contents string) {
	r.t.Helper()

	if contents == "" {
		r.git("rm", "-q", file)
	} else {
		if err := os.WriteFile(r.dir+"/"+file, []byte(contents), 0o600); err != nil {
			r.t.Fatal(err)
		}

		r.git("add", file)
	}

	r.git("commit", "-q", "-m", "change "+file)
}

// scanned returns the patches of the commits that logOptions selects at HEAD,
// as betterleaks git reads them.
func (r *repository) scanned() string {
	r.t.Helper()

	head := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	parents := strings.Fields(r.git("log", "-1", "--format=%P", "HEAD"))

	return r.git(append([]string{"log", "-p"}, strings.Fields(logOptions(head, parents))...)...)
}

// The positive control: a pull request's merge, as a forge checks it, of a
// commit that adds a value and one that removes it. The negative control: a
// value committed before the change, which its commits do not hold.
func TestLogOptionsMerge(t *testing.T) {
	r := newRepository(t)
	r.commit("before", "value-before-the-change\n")
	r.git("switch", "-q", "-c", "change")
	r.commit("added", "value-added-then-removed\n")
	r.commit("added", "")
	r.git("switch", "-q", "main")
	r.commit("main", "value-on-main\n")
	r.git("merge", "-q", "--no-ff", "-m", "merge", "change")

	got := r.scanned()
	if !strings.Contains(got, "+value-added-then-removed") {
		t.Errorf("the commits scanned miss the value one adds:\n%s", got)
	}

	for _, value := range []string{"value-before-the-change", "value-on-main"} {
		if strings.Contains(got, value) {
			t.Errorf("the commits scanned hold %s, which the change does not add:\n%s", value, got)
		}
	}
}

// The history scan reads every commit HEAD holds, a value a later commit removed and
// what a merge brought in included, and none of another branch.
func TestHistoryOptions(t *testing.T) {
	r := newRepository(t)
	r.commit("removed", "value-removed-since\n")
	r.commit("removed", "")
	r.git("switch", "-q", "-c", "change")
	r.commit("merged", "value-merged\n")
	r.git("switch", "-q", "main")
	r.commit("trunk", "value-on-main\n")
	r.git("merge", "-q", "--no-ff", "-m", "merge", "change")
	r.git("switch", "-q", "-c", "elsewhere")
	r.commit("elsewhere", "value-elsewhere\n")

	got := r.git(append([]string{"log", "-p"}, strings.Fields(changes+"main")...)...)

	for value, want := range map[string]bool{
		"value-removed-since": true, "value-merged": true, "value-on-main": true,
		"value-elsewhere": false,
	} {
		if strings.Contains(got, "+"+value) != want {
			t.Errorf("the commits scanned hold %s: %v, want %v", value, !want, want)
		}
	}
}

// Of a commit that is no merge, HEAD alone is scanned: its own change, not its
// parent's.
func TestLogOptionsCommit(t *testing.T) {
	r := newRepository(t)
	r.commit("first", "value-of-the-root\n")

	if got := r.scanned(); !strings.Contains(got, "+value-of-the-root") {
		t.Errorf("the root commit's scan misses its value:\n%s", got)
	}

	r.commit("second", "value-of-head\n")

	got := r.scanned()
	if !strings.Contains(got, "+value-of-head") {
		t.Errorf("the commits scanned miss HEAD's value:\n%s", got)
	}

	if strings.Contains(got, "value-of-the-root") {
		t.Errorf("the commits scanned hold the parent's value:\n%s", got)
	}
}

// results reads the results of betterleaks's SARIF report, none when it
// has none, and refuses what is not one report of one run.
func TestResults(t *testing.T) {
	const finding = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"betterleaks"}},` +
		`"results":[{"ruleId":"github-pat","message":{"text":"a token"}}]}]}`

	got, err := results(finding)
	if err != nil || len(got) != 1 {
		t.Errorf("results = %v, %v; want one result", got, err)
	}

	none, err := results(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"betterleaks"}}}]}`)
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("results = %v, %v; want an empty list", none, err)
	}

	for _, report := range []string{"", "FTL unable to load config", `{"version":"2.1.0","runs":[]}`} {
		if _, err := results(report); err == nil {
			t.Errorf("results(%q) read it as a report", report)
		}
	}
}
