// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package compat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
)

func TestKubernetesProgram(t *testing.T) {
	for tag, pkg := range map[string]string{
		"v1.14.7": "talos114", "v1.9.0": "talos19", "v1.15.0-beta.1": "talos115",
	} {
		program, err := compat.KubernetesProgram(tag)
		if err != nil {
			t.Fatalf("KubernetesProgram(%s): %v", tag, err)
		}

		if !strings.Contains(program, "/compatibility/"+pkg+`"`) {
			t.Errorf("KubernetesProgram(%s) does not import %s:\n%s", tag, pkg, program)
		}
	}

	if _, err := compat.KubernetesProgram("latest"); err == nil {
		t.Error("a tag that is not SemVer was accepted")
	}
}

func TestReleases(t *testing.T) {
	const (
		git   = compat.Repo + ".git"
		file  = compat.Repo + "/releases/latest/download/talosctl-linux-"
		older = "v1.14.8"
		newer = "v1.15.0"
	)

	for name, tt := range map[string]struct{ pins, want []string }{
		"clusters, each once": {
			[]string{git, newer, git, older, git, newer},
			[]string{older, newer},
		},
		"the talosctl package": {
			[]string{compat.TalosctlPackage, "1.15.0-r1"}, []string{newer},
		},
		"the files of a talosctl release": {
			[]string{file + "amd64", newer, file + "arm64", newer}, []string{newer},
		},
		"clusters before the package": {
			[]string{compat.TalosctlPackage, "1.15.0-r0", git, older}, []string{older},
		},
		"no Talos": {
			[]string{"https://packages.wolfi.dev/os?name=git", "2.56.1-r3"}, nil,
		},
	} {
		got := compat.Releases(func(yield func(setter, version string) bool) {
			for pin := range slices.Chunk(tt.pins, 2) {
				if !yield(pin[0], pin[1]) {
					return
				}
			}
		})
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: Releases = %q, want %q", name, got, tt.want)
		}
	}
}

func TestRuns(t *testing.T) {
	const release = "v1.14.8"

	for setter, version := range map[string]string{
		compat.Repo + ".git": release, compat.Image: release, compat.TalosctlPackage: "1.14.8-r0",
		"ghcr.io/siderolabs/installer":                                 release,
		"factory.talos.dev/metal-installer/" + strings.Repeat("a", 64): release,
	} {
		if got, ok := compat.Runs(setter, version); !ok || got != release {
			t.Errorf("Runs(%s) = %q, %v, want %s", setter, got, ok, release)
		}
	}

	if got, ok := compat.Runs("ghcr.io/siderolabs/omni", release); ok {
		t.Errorf("Omni's image names Talos %s", got)
	}
}
