// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	commit = "494aebd61a97f37ecc89458445b1a659d9d23633"
	// builtPin is the pin of a tool built from source.
	builtPin = "X_GIT: v1.2.3@sha1:" + commit + " # pin: pkg:github/x/x\n"
)

// A tool built from source is a tag pinned at its commit, in any YAML or Go file, with
// the reason the comment above it gives.
func TestSourcesIn(t *testing.T) {
	got, err := sourcesIn(pinned(t, tree.Files{
		"modules/x/x/cmd/x/pins.yaml": "# Built from source: its releases carry checksum files\n" +
			"# alone, unsigned.\n" + builtPin +
			"# A package, not built here.\nX_APK: 1.2.3-r0 # pin: pkg:apk/wolfi/x\n",
		".github/workflows/a.yaml": "uses: actions/cache@" + commit +
			" # pin: pkg:github/actions/cache\n",
		"dagger.toml": "[modules.z]\nsource = \"github.com/z/z@" + commit +
			"\" # pin: pkg:github/z/z@main\n",
		"modules/y/y/cmd/y/pinned.go": "package main\n\nconst (\n" +
			"\t// Built from source: it is rebuilt\n\t// with plugins.\n" +
			"\ty = \"v1.2.3@sha1:" + commit + "\" // pin: pkg:github/y/y\n)\n",
	}))
	if err != nil {
		t.Fatal(err)
	}

	want := []builtFromSource{
		{"modules/x/x/cmd/x", "its releases carry checksum files alone, unsigned"},
		{"modules/y/y/cmd/y", "it is rebuilt with plugins"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("sourcesIn = %+v, want %+v", got, want)
	}
}

func TestSourcesInWantsAReason(t *testing.T) {
	for name, above := range map[string]string{
		"no comment":       "",
		"another comment":  "# Pinned for a fix.\n",
		"reason not first": "# Pinned for a fix. Built from source: a reason.\n",
		"empty reason":     "# Built from source: .\n",
		"comment too high": "# Built from source: a reason.\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := sourcesIn(pinned(t, tree.Files{"a/env.yaml": above + builtPin}))
			if err == nil || !strings.Contains(err.Error(), "a/env.yaml pins X_GIT") {
				t.Errorf("sourcesIn error = %v, want one naming the pin", err)
			}
		})
	}
}
