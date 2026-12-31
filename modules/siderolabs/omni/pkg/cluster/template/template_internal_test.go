// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package template

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// timeSync is a Talos document, which is no template.
const timeSync = "kind: TimeSyncConfig\n"

// Each template is an item, keyed by its path, that reads itself and the patch
// files it names, so a patch two templates name is read by both; the stand-in
// for all of them finds each file once.
func TestItems(t *testing.T) {
	const (
		one, two     = "clusters/one.yaml", "clusters/two.yaml"
		disk, shared = "clusters/disk.yaml", "patches/time.yaml"
	)

	source := tree.Files{
		one: "kind: Cluster\nname: one\npatches:\n- file: ../" + shared + "\n" +
			"---\nkind: Workers\npatches:\n- file: disk.yaml\n",
		two:    "kind: Cluster\nname: two\npatches:\n- file: ../" + shared + "\n",
		shared: timeSync,
		disk:   "kind: UserVolumeConfig\n",
	}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{one: {one, shared, disk}, two: {two, shared}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("items = %q, want %q", got, want)
	}

	all, err := files(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{disk, one, two, shared}; !slices.Equal(all, want) {
		t.Errorf("files = %q, want %q", all, want)
	}
}

func TestIsTemplate(t *testing.T) {
	for contents, want := range map[string]bool{
		"kind: Cluster\nname: khres\n---\nkind: ControlPlane\n": true,
		"kind: Cluster\napiVersion: v1\n":                       false,
		"kind: Machine\n":                                       false,
		"":                                                      false,
		"- a\n- b\n":                                            false,
		"kind: [Cluster\n":                                      false,
	} {
		if got := IsTemplate(contents); got != want {
			t.Errorf("IsTemplate(%q) = %v, want %v", contents, got, want)
		}
	}
}

// A template's versions and patches come back by the document that applies
// them; anything else is ErrNotTemplate.
func TestParse(t *testing.T) {
	got, err := Parse(`kind: Cluster
name: khres
kubernetes:
  version: v1.37.3
talos:
  version: v1.14.7
patches:
- file: patches/cluster/time-sync.yaml
---
kind: ControlPlane
machines: [a]
---
kind: Workers
machines: [b]
patches:
- file: patches/workers/build-cache.yaml
---
kind: Machine
name: b
patches:
- name: inline
  inline:
    apiVersion: v1alpha1
`)
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "khres" || got.Kubernetes != "v1.37.3" || got.Talos != "v1.14.7" ||
		len(got.Cluster) != 1 || got.Cluster[0].File != "patches/cluster/time-sync.yaml" ||
		len(got.ControlPlane) != 0 ||
		len(got.Workers) != 1 || got.Workers[0].File != "patches/workers/build-cache.yaml" ||
		!got.MachinePatches || !slices.Equal(got.Machines, []string{"a", "b"}) {
		t.Errorf("Parse = %+v", got)
	}

	for _, other := range []string{
		"apiVersion: v1\nkind: Cluster\n",
		"kind: ConfigMap\n",
		"- a list\n",
		"",
	} {
		if _, err := Parse(other); !errors.Is(err, ErrNotTemplate) {
			t.Errorf("Parse(%q) = %v, want ErrNotTemplate", other, err)
		}
	}
}

// The control plane's machines come first, wherever its document is.
func TestParseMachineOrder(t *testing.T) {
	got, err := Parse("kind: Cluster\n---\nkind: Workers\nmachines: [b, c]\n" +
		"---\nkind: ControlPlane\nmachines: [a]\n")
	if err != nil || !slices.Equal(got.Machines, []string{"a", "b", "c"}) {
		t.Errorf("Parse = %+v, %v", got, err)
	}
}

// A template and a patch whose paths mean others as patterns are read, and the
// others are not.
func TestItemsNamedAsPatterns(t *testing.T) {
	const at, patch = "clusters/[ab].yaml", "clusters/[cd].yaml"

	source := tree.Files{
		at:                "kind: Cluster\nname: one\npatches:\n- file: '[cd].yaml'\n",
		patch:             timeSync,
		"clusters/a.yaml": timeSync,
		"clusters/c.yaml": timeSync,
	}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	read, err := source.Matching(t.Context(), got[at])
	if err != nil || !slices.Equal(read, []string{at, patch}) {
		t.Errorf("%s reads %q, %v; want itself and its patch", at, read, err)
	}
}
