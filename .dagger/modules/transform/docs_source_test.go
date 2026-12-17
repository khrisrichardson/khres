// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// gitPins is the git pin transformer, as the docs name it.
const gitPins = "git/git"

func TestSource(t *testing.T) {
	const (
		derived = "derived from `dagger.toml`"
		talos   = "https://github.com/siderolabs/talos.git"
	)

	owners := map[string]string{talos: gitPins}
	for setter, want := range map[string]string{
		"dagger.toml":             derived,
		"dagger.toml@digest":      "an image digest, " + derived,
		"dagger.toml@linux/amd64": "a CLI archive's SHA-256, " + derived,
		"schematic.yaml":          "derived from `schematic.yaml`",
		talos:                     "`" + gitPins + "`",
	} {
		if got := source(setter, owners); got != want {
			t.Errorf("source(%q) = %q, want %q", setter, got, want)
		}
	}
}

func TestPinRow(t *testing.T) {
	const (
		repo   = "https://github.com/siderolabs/conform.git"
		commit = "18598907d4315be915a0c446fdd8aa9b47ba2c22"
	)

	pins, ok := khrespins.Parse("GITHUB_COM_SIDEROLABS_CONFORM_GIT: v0.1.0@sha1:" + commit +
		" # kpt-set: ${" + repo + "}@sha1:${" + repo + "?ref/hash/string}")
	if !ok || len(pins) != 2 {
		t.Fatalf("Parse read %d pins", len(pins))
	}

	sources := pinSources{owners: map[string]string{repo: gitPins}}

	setter, from, value, ok := sources.row(&pins[0])
	if want := "`git/git`, by commit"; !ok || setter != repo || from != want ||
		value != "v0.1.0@sha1:"+commit {
		t.Errorf("row(tag) = %q, %q, %q, %v", setter, from, value, ok)
	}
	// A Transformer that moves the pin along a branch makes it a branch's.
	sources.branches = map[string]bool{repo: true}
	if _, from, _, _ := sources.row(&pins[0]); from != "`git/git`, a branch, by commit" {
		t.Errorf("row(branch) from = %q", from)
	}

	if _, _, _, ok := sources.row(&pins[1]); ok {
		t.Error("row gave the commit setter a row of its own")
	}
}

func TestOwners(t *testing.T) {
	const (
		repo  = "https://github.com/siderolabs/talos.git"
		image = "ghcr.io/siderolabs/talos"
	)

	transformers := []pinTransformer{{name: gitPins}, {name: "google/go-containerregistry"}}

	got, err := owners([]string{repo, image}, transformers, [][]string{{repo}, {image}})
	if err != nil || got[repo] != gitPins || got[image] != "google/go-containerregistry" {
		t.Errorf("owners = %v, %v", got, err)
	}
	// A setter none pins, or two do, fails the table.
	_, err = owners([]string{repo, "talos-next"}, transformers, [][]string{{repo}, {repo}})
	if err == nil || !strings.Contains(err.Error(), "both git/git and google/go-containerregistry") ||
		!strings.Contains(err.Error(), "no pin transformer pins ${talos-next}") {
		t.Errorf("owners error = %v", err)
	}
}

func TestWiderSource(t *testing.T) {
	const (
		tag, commit = "`git/git`", "`git/git`, by commit"
		a, b        = "`a/a`", "`b/b`"
	)
	for _, c := range [][3]string{
		{tag, commit, commit},
		{commit, tag, commit},
		{b, a, a},
		{a, b, a},
	} {
		if got := widerSource(c[0], c[1]); got != c[2] {
			t.Errorf("widerSource(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
