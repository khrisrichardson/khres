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
	goB    = "b/pinned.go"
	git    = "pkg:apk/wolfi/git"
	file   = "pkg:github/o/r?file_name=r-*.zip"
)

// Each Wolfi package and release file pinned is an item, keyed by its Package
// URL without a version, that reads the files that pin it, YAML or Go, wherever
// they are and at whichever version; a pinned Git tag is none.
func TestFind(t *testing.T) {
	source := tree.Files{
		envA: "GIT: 2.1-r0 # pin: " + git + "\n" +
			"R: v1.2.0@" + digest + " # pin: " + file + "\n",
		goB: "package b\n\nconst (\n\tgit = \"2.2-r0\" // pin: " + git + "\n" +
			"\tr = \"v1.3.0@" + digest + "\" // pin: " + file + "\n" +
			"\tt = \"v1.0.0\" // pin: pkg:github/o/t\n)\n",
	}

	found, err := Find(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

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

	want := map[string][]string{git: {envA, goB}, file: {envA, goB}}
	if !maps.EqualFunc(read, want, slices.Equal) {
		t.Errorf("items = %q, want %q", read, want)
	}
}

// A release file no digest fixes, and a pin with no marker, are errors that name
// the file, never skipped.
func TestFindRefuses(t *testing.T) {
	for name, source := range map[string]tree.Files{
		"no digest": {envA: "R: v1.2.0 # pin: " + file + "\n"},
		"no digest in Go": {
			envA: "package a\n", goB: "package b\n\nconst r = \"v1.2.0\" // pin: " + file + "\n",
		},
		"no marker": {envA: "GIT: 2.1-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n"},
	} {
		_, err := Find(t.Context(), source)
		if err == nil || (!strings.Contains(err.Error(), envA) && !strings.Contains(err.Error(), goB)) {
			t.Errorf("%s: Find = %v, want an error that names the file", name, err)
		}
	}
}

// A package pinned in a file whose path means another as a pattern reads that
// file, and not the other.
func TestItemsNamedAsPatterns(t *testing.T) {
	const at = "[ab]/env.yaml"

	source := tree.Files{at: "GIT: 2.1-r0 # pin: " + git + "\n", "a/env.yaml": "name: env\n"}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	read, err := source.Matching(t.Context(), got[git])
	if err != nil || !slices.Equal(read, []string{at}) {
		t.Errorf("%s reads %q, %v; want %s", git, read, err, at)
	}
}
