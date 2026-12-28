// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/transform/marked"
)

const (
	// gitPins is the git pin transformer, as the docs name it.
	gitPins = "git/git"
	// npmPins is npm's.
	npmPins = "npm/cli"
	// goPins is a Go file that pins.
	goPins = "m/pinned.go"
)

func TestSource(t *testing.T) {
	const (
		derived = "derived from `dagger.toml`"
		talos   = "https://github.com/siderolabs/talos.git"
	)

	owners := map[string]string{talos: gitPins}
	for setter, want := range map[string]string{
		"dagger.toml":             derived,
		"dagger.toml@digest":      derived,
		"dagger.toml@linux/amd64": derived,
		"schematic.yaml":          "derived from `schematic.yaml`",
		talos:                     "`" + gitPins + "`",
	} {
		if got := source(setter, owners); got != want {
			t.Errorf("source(%q) = %q, want %q", setter, got, want)
		}
	}
}

// pinned returns the marked pins of files.
func pinned(t *testing.T, files tree.Files) []marked.Pin {
	t.Helper()

	pins, err := marked.Read(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	return pins
}

// A pins table has one row per package at one version, whatever its markers and
// setters write, and says what moves it from the setter beside it or, with none, the one
// its marker implies.
func TestPinRows(t *testing.T) {
	const (
		repo    = "https://github.com/siderolabs/conform.git"
		purl    = "pkg:github/siderolabs/conform"
		envPath = "b/env.yaml"
		// verifies is what the git transformer says verifies a pin.
		verifies = "its commit"
		digest   = "3d5d3cc018e576651eeaa7e8175bce485baa96d522d17676510d3ec17b8d87b5"
		gitPin   = ": v0.1.0@sha1:" + commit + " # pin: " + purl
		engine   = "e: registry.dagger.io/engine:v1.0.0@sha256:" + digest
		engines  = "pkg:oci/engine?repository_url=registry.dagger.io"
		// inGo is the setter the marker of a Go file's pin implies.
		inGo = "https://www.npmjs.com/package/x"
	)

	pins := pinned(t, tree.Files{
		envPath: "GIT" + gitPin + " # kpt-set: ${" + repo + "}@sha1:${" + repo +
			"?ref/hash/string}\nNEXT: v0.2.0 # pin: " + purl + " # kpt-set: ${" + repo + "?next}\n",
		"a/other.yaml": engine + " # pin: " + engines + "/engine # kpt-set: " +
			"registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n",
		"c/other.yaml": engine + " # pin: " + engines + "%2Fengine # kpt-set: " +
			"registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n",
		goPins: "package m\n\nconst (\n\tv = \"3.0.0\" // pin: pkg:npm/x\n" +
			"\tw = \"4.0.0\" // pin: pkg:gem/x\n)\n",
	})

	sources := pinSources{
		owners: map[string]string{
			repo: gitPins, repo + "?next": gitPins, inGo: npmPins,
		},
		branches: map[string]bool{repo: true},
		verifies: map[string]string{gitPins: verifies, npmPins: "its integrity"},
	}

	got, err := sources.rows(".", pins)
	if err != nil {
		t.Fatal(err)
	}

	want := []pinRow{
		{"pkg:gem/x", "by hand", "", "4.0.0", []string{goPins}},
		{
			purl, "`git/git`, a branch, by commit", verifies,
			"v0.1.0@sha1:" + commit,
			[]string{envPath},
		},
		{purl, "`git/git`", verifies, "v0.2.0", []string{envPath}},
		{"pkg:npm/x", "`npm/cli`", "its integrity", "3.0.0", []string{goPins}},
		{
			engines + "/engine", "derived from `dagger.toml`", "its source, `dagger.toml`",
			"v1.0.0@sha256:" + digest,
			[]string{"a/other.yaml", "c/other.yaml"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows =\n%+v\nwant\n%+v", got, want)
	}
}

// What a pin transformer may claim is what the YAML pins' setters name and what the
// markers of the pins with no setter imply, but for a file of the workspace and a
// package nothing can look up.
func TestClaimable(t *testing.T) {
	files := tree.Files{
		"a/env.yaml": "a: 1 # pin: pkg:npm/a # kpt-set: ${https://www.npmjs.com/package/a}\n" +
			"b: 1 # kpt-set: ${dagger.toml}\n",
		goPins: "package m\n\nconst (\n\tv = \"3.0.0\" // pin: pkg:npm/x\n" +
			"\tw = \"4.0.0\" // pin: pkg:gem/x\n)\n",
	}

	inYAML, err := khrespins.Read(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"https://www.npmjs.com/package/a", "https://www.npmjs.com/package/x"}
	if got := claimable(inYAML, pinned(t, files)); !slices.Equal(got, want) {
		t.Errorf("claimable = %q, want %q", got, want)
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
