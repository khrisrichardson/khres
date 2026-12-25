// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"strings"
	"testing"
)

// Fixture values the tests share: an example CLI, not a real one, the
// branch a branch module follows, and the tag of a release.
const (
	widget     = "widget"
	mainBranch = "main"
	newTag     = "v1.0.0"
)

func TestNewestRelease(t *testing.T) {
	got, err := newestRelease([]string{
		"refs/tags/v1.9.0", "v1.10.0", "v1.11.0-rc.1", "v1.10.1+build", "v2", "latest",
	})
	if err != nil || got != "v1.10.0" {
		t.Errorf("newestRelease = %q, %v; want v1.10.0", got, err)
	}

	if _, err := newestRelease([]string{"v0.1.0-alpha.33"}); err == nil {
		t.Error("newestRelease picked a prerelease when no release exists")
	}
}

func TestSDKMatchesThisModule(t *testing.T) {
	got, err := sdk()
	if err != nil {
		t.Fatal(err)
	}

	if got.Go == "" || !strings.HasPrefix(got.Version, "v") {
		t.Errorf("sdk() = %+v", got)
	}
}

// A branch is built from source, so it excludes a tag and an install that
// takes a release; without a branch, the install is as given.
func TestRefInstall(t *testing.T) {
	for _, tc := range []struct {
		tag, branch, install, want string
		fails                      bool
	}{
		{tag: newTag, install: installAuto, want: installAuto},
		{branch: mainBranch, install: installAuto, want: installSource},
		{branch: mainBranch, install: installSource, want: installSource},
		{tag: newTag, branch: mainBranch, install: installAuto, fails: true},
		{branch: mainBranch, install: installRelease, fails: true},
	} {
		got, err := refInstall(tc.tag, tc.branch, tc.install)
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("refInstall(%q, %q, %q) = %q, %v; want %q, failing %v",
				tc.tag, tc.branch, tc.install, got, err, tc.want, tc.fails)
		}
	}
}

// A branch Transformer joins a project's Git Transformers as a document of its
// own, unless one of the same name is already declared.
func TestWithDocument(t *testing.T) {
	const existing = "kind: Transformer\nmetadata:\n  name: a\n"

	got, err := withDocument(existing, "b", "kind: Transformer\nmetadata:\n  name: b\n")
	if want := existing + "---\nkind: Transformer\nmetadata:\n  name: b\n"; err != nil || got != want {
		t.Errorf("withDocument = %q, %v, want %q", got, err, want)
	}

	if _, err := withDocument(existing, "a", "kind: Transformer\n"); err == nil {
		t.Error("withDocument added a second Transformer of a")
	}
}

func TestParseEnv(t *testing.T) {
	got, err := parseEnv([]string{"A=1", "B=x=y", "C="})
	if want := map[string]string{"A": "1", "B": "x=y", "C": ""}; err != nil || !maps.Equal(got, want) {
		t.Errorf("parseEnv = %v, %v; want %v", got, err, want)
	}

	if got, err := parseEnv(nil); len(got) != 0 || err != nil {
		t.Errorf("parseEnv(nil) = %v, %v; want none", got, err)
	}

	for _, bad := range [][]string{{"A"}, {"=1"}, {"A=1", "A=2"}} {
		if _, err := parseEnv(bad); err == nil {
			t.Errorf("parseEnv(%q) gave no error", bad)
		}
	}
}
