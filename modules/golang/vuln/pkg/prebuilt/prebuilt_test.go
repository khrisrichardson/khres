// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package prebuilt

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	digest = "sha256:11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e"
	envA   = "a/env.yaml"
	envB   = "b/env.yaml"
	files  = "https://github.com/o/r/releases/latest/download/r-*.zip"
)

// Each Wolfi package and release file pinned is an item, keyed by its Package
// URL without a version, that reads the files that pin it, wherever they are
// and at whichever version; a pinned Git tag is none.
func TestFind(t *testing.T) {
	source := tree.Files{
		envA: "GIT: 2.1-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n" +
			"R: v1.2.0@" + digest + " # kpt-set: ${" + files + "}\n" +
			"R_ASSET: r-v1.2.0.zip # kpt-set: ${" + files + "?asset}\n",
		envB: "GIT: 2.2-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n" +
			"R: v1.3.0@" + digest + " # kpt-set: ${" + files + "}\n" +
			"R_ASSET: r-v1.3.0.zip # kpt-set: ${" + files + "?asset}\n" +
			"T: v1.0.0 # kpt-set: ${https://github.com/o/t.git}\n",
	}

	found, err := Find(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	const git, file = "pkg:apk/wolfi/git", "pkg:github/o/r?file_name=r-*.zip"
	if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, []string{git, file}) {
		t.Fatalf("Find found %q, want %q and %q", got, git, file)
	}

	if got, want := found[git].Wolfi, []string{"git=2.1-r0", "git=2.2-r0"}; !slices.Equal(got, want) {
		t.Errorf("git is pinned at %q, want %q", got, want)
	}

	urls := make([]string, 0, len(found[file].Assets))
	for i := range found[file].Assets {
		urls = append(urls, found[file].Assets[i].URL())
	}

	const released = "https://github.com/o/r/releases/download/"
	if want := []string{
		released + "v1.2.0/r-v1.2.0.zip", released + "v1.3.0/r-v1.3.0.zip",
	}; !slices.Equal(urls, want) {
		t.Errorf("the release's files are %q, want %q", urls, want)
	}

	read, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{git: {envA, envB}, file: {envA, envB}}
	if !maps.EqualFunc(read, want, slices.Equal) {
		t.Errorf("items = %q, want %q", read, want)
	}
}

// A release file named by a pattern, with no setter that pins the name it
// matched, is an error, never skipped.
func TestFindRefusesUnnamed(t *testing.T) {
	source := tree.Files{envA: "R: v1.2.0@" + digest + " # kpt-set: ${" + files + "}\n"}

	_, err := Find(t.Context(), source)
	if err == nil || !strings.Contains(err.Error(), envA) {
		t.Errorf("Find = %v, want an error that names the file", err)
	}
}
