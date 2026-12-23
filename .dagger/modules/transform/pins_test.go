// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// A version reads as a reader names it, whatever form its tag takes.
func TestVersion(t *testing.T) {
	for tag, want := range map[string]string{
		"v1.14.7":        "v1.14.7",
		"1.27.4-r0":      "1.27.4",
		"v1.0.0-beta.30": "v1.0.0-beta.30",
	} {
		if got := version(tag); got != want {
			t.Errorf("version(%q) = %q, want %q", tag, got, want)
		}
	}
}

// Each component of the versions list is found by one package of these purls,
// as the marker package writes them.
func TestComponents(t *testing.T) {
	pins := pinned(t, tree.Files{"a.yaml": "a: v1.0.0 # pin: pkg:oci/engine?repository_url=" +
		"registry.dagger.io/engine\nb: 1.27.5-r0 # pin: pkg:apk/wolfi/go-1.27\n" +
		"c: 0.12.0-r5 # pin: pkg:apk/wolfi/gofumpt\nd: v1.14.8 # pin: pkg:oci/talos?repository_url=" +
		"ghcr.io/siderolabs/talos\ne: v1.15.0 # pin: pkg:github/siderolabs/talos\n"})

	for i, want := range []string{"v1.0.0", "1.27.5-r0", "v1.14.8"} {
		var got []string

		for j := range pins {
			if components[i].purl.MatchString(pins[j].Purl) {
				got = append(got, pins[j].Version)
			}
		}

		if !slices.Equal(got, []string{want}) {
			t.Errorf("%s matches the pins at %q, want %s", components[i].label, got, want)
		}
	}
}

// Only the functions that claim a setter move pins: one that does not answer
// --claims, as the kustomize formatter does not, claims none, and is left
// out, and the rest keep their order.
func TestMovesPins(t *testing.T) {
	claims := [][]string{{"ghcr.io/o/r"}, nil, {}, {"https://github.com/o/r.git", "x"}}
	if got := movesPins(claims); !slices.Equal(got, []int{0, 3}) {
		t.Errorf("movesPins = %v, want [0 3]", got)
	}
}

// The setters a pin transformer may claim leave out those derived from a file
// of the workspace, once each and sorted.
func TestClaimable(t *testing.T) {
	pins := []khrespins.Pin{
		{Setter: "b"}, {Setter: "dagger.toml@digest"}, {Setter: "a"}, {Setter: "b"},
	}
	if got := claimable(pins); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("claimable = %q", got)
	}
}

// A git Transformer whose ref is a branch is found by its apiVersion and kind
// in any YAML file, and neither another API's Transformer nor a document of
// another kind at the path a git Transformer once had is.
func TestReadBranchPins(t *testing.T) {
	const branchRef = "spec:\n  gitRepository:\n    ref:\n      type: branch\n      name: main\n"

	source := tree.Files{
		"anywhere/branches.yml": "apiVersion: git.git.khres.dev/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: https://github.com/o/found.git\n" + branchRef,
		"modules/o/r/krm/transformers/khres.dev/git/git/resources.yaml": "apiVersion: v1\n" +
			"kind: ConfigMap\nmetadata:\n  name: https://github.com/o/config.git\n" + branchRef,
		"other.yaml": "apiVersion: cli.cli.khres.dev/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: https://github.com/o/other.git\n" + branchRef,
	}

	got, err := readBranchPins(t.Context(), source)
	if want := map[string]bool{"https://github.com/o/found.git": true}; err != nil ||
		!maps.Equal(got, want) {
		t.Errorf("readBranchPins = %v, %v; want %v", got, err, want)
	}
}
