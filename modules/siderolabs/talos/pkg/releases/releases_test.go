// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package releases_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"
)

const (
	commit = "@sha1:0589c17680e5eeec00006e2f441222b0f18c7ee9"
	digest = "@sha256:cf23135c4dc42f4031f6e68af92e312f2a1540c4071005d47ed82dbd58201cc3"
	purl   = "pkg:github/siderolabs/talos"

	// release is a Talos release, and yamlFile and goFile the files that pin it.
	release  = "v1.14.9"
	yamlFile = "env.yaml"
	goFile   = "pinned.go"
)

// constant is a Go file that pins value, marked with purl.
func constant(value, purl string) string {
	return "package m\n\nconst talos = \"" + value + "\" // pin: " + purl + "\n"
}

// A Go pin is of the source its YAML form's setter names, so each names the same
// Talos releases.
func TestRead(t *testing.T) {
	const file = "?file_name=talosctl-linux-amd64"

	for name, tt := range map[string]struct {
		// setter and value are the YAML form, and purl what marks both.
		setter, value, purl, version string
	}{
		"clusters": {compat.Repo + ".git", release + commit, purl, release},
		"a talosctl release file": {
			compat.Repo + "/releases/latest/download/talosctl-linux-amd64",
			release + digest, purl + file, release,
		},
		"the talosctl package": {
			compat.TalosctlPackage, "1.14.9-r0", "pkg:apk/wolfi/talosctl", "1.14.9-r0",
		},
		"the image": {
			compat.Image, release + digest,
			"pkg:oci/talos?repository_url=" + compat.Image, release,
		},
	} {
		yaml := tree.Files{yamlFile: "talos: " + tt.value + " # pin: " + tt.purl +
			" # kpt-set: ${" + tt.setter + "}\n"}
		golang := tree.Files{goFile: constant(tt.value, tt.purl)}

		for file, files := range map[string]tree.Files{yamlFile: yaml, goFile: golang} {
			got, err := releases.Read(t.Context(), files)

			want := []releases.Pin{{File: file, Name: "talos", Source: tt.setter, Version: tt.version}}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%s in %s: Read = %+v, %v; want %+v", name, file, got, err, want)
			}
		}
	}
}

// A pin of another package, or of one tool built from the Talos repository, names no
// Talos release.
func TestReadOthers(t *testing.T) {
	const others = "ghcr.io/example/talos"

	for name, tt := range map[string]struct{ value, purl, source string }{
		"the next talosctl": {"v1.15.0-rc.0" + commit, purl + "#cmd/talosctl", ""},
		"another repository": {
			"v1.6.0" + commit, "pkg:github/siderolabs/omni", "https://github.com/siderolabs/omni.git",
		},
		"another owner's repository": {
			"v1.6.0" + commit, "pkg:github/example/talos", "https://github.com/example/talos.git",
		},
		"another package": {
			"2.56.1-r4", "pkg:apk/wolfi/git", "https://packages.wolfi.dev/os?name=git",
		},
		"another image": {
			"v1.6.0" + digest, "pkg:oci/talos?repository_url=" + others, others,
		},
		"a package no setter names": {"1.27.5", "pkg:golang/go", ""},
	} {
		got, err := releases.Read(t.Context(), tree.Files{goFile: constant(tt.value, tt.purl)})
		if err != nil || len(got) != 1 || got[0].Source != tt.source || len(releases.Of(got)) != 0 {
			t.Errorf("%s: Read = %+v, %v; want one pin of %q, of no Talos release", name, got, err,
				tt.source)
		}
	}
}

// The Talos releases are those the pins of Talos's repository name, in YAML and Go,
// each once, with a cluster's installer that has no marker.
func TestOf(t *testing.T) {
	const setter = "${" + compat.Repo + ".git}"

	pins, err := releases.Read(t.Context(), tree.Files{
		"cluster.yaml": "image: ghcr.io/siderolabs/talos:v1.14.7 # kpt-set: " +
			"ghcr.io/siderolabs/talos:" + setter + "\n",
		yamlFile:   "talos: v1.15.0 # kpt-set: " + setter + "\n",
		"git.yaml": "git: 2.56.1-r3 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
		goFile:     constant("v1.15.0"+commit, purl),
		"other.go": constant("v1.13.2"+commit, purl),
	})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := releases.Of(pins), []string{
		"v1.13.2", "v1.14.7", "v1.15.0",
	}; !slices.Equal(got, want) {
		t.Errorf("Of = %q, want %q", got, want)
	}
}

// A marker that cannot be read fails, since its pin would go unread.
func TestReadUnreadable(t *testing.T) {
	if got, err := releases.Read(
		t.Context(), tree.Files{goFile: constant(release, "talos")},
	); err == nil {
		t.Errorf("Read = %+v, want an error", got)
	}
}
