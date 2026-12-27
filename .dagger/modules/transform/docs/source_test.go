// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/transform/marked"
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
// setters write, and says what moves it from the setter beside it.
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
	)

	pins := pinned(t, tree.Files{
		envPath: "GIT" + gitPin + " # kpt-set: ${" + repo + "}@sha1:${" + repo +
			"?ref/hash/string}\nNEXT: v0.2.0 # pin: " + purl + " # kpt-set: ${" + repo + "?next}\n",
		"a/other.yaml": engine + " # pin: " + engines + "/engine # kpt-set: " +
			"registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n",
		"c/other.yaml": engine + " # pin: " + engines + "%2Fengine # kpt-set: " +
			"registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n",
		"m/pins.go": "package m\n\nconst v = \"3.0.0\" // pin: pkg:npm/x\n",
	})

	sources := pinSources{
		owners:   map[string]string{repo: gitPins, repo + "?next": gitPins},
		branches: map[string]bool{repo: true},
		verifies: map[string]string{gitPins: verifies},
	}

	got, err := sources.rows(".", pins)
	if err != nil {
		t.Fatal(err)
	}

	want := []pinRow{
		{
			purl, "`git/git`, a branch, by commit", verifies,
			"v0.1.0@sha1:" + commit,
			[]string{envPath},
		},
		{purl, "`git/git`", verifies, "v0.2.0", []string{envPath}},
		{"pkg:npm/x", "by hand", "", "3.0.0", []string{"m/pins.go"}},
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
