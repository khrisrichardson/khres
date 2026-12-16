// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"slices"
	"testing"
)

func TestKustomization(t *testing.T) {
	k, err := Parse(`resources:
- ../../patches/cluster
- installer.yaml
- https://example.invalid/base
components:
- ../components/extra
transformers:
- transformer.yaml
- ../shared
generators:
- https://example.invalid/generator.yaml
bases:
- ../legacy
- github.com/org/repo/base?ref=v1
`)
	if err != nil {
		t.Fatal(err)
	}

	const dir = "env/a/base"
	if got, want := k.Dirs(dir), []string{
		"env/patches/cluster", "env/a/components/extra", "env/a/legacy",
	}; !slices.Equal(got, want) {
		t.Errorf("Dirs = %q, want %q", got, want)
	}

	if got, want := k.Plugins(dir), []string{dir + "/transformer.yaml"}; !slices.Equal(got, want) {
		t.Errorf("Plugins = %q, want %q", got, want)
	}

	if got, want := k.Named(dir), []string{
		"env/patches/cluster", dir + "/installer.yaml", "env/a/components/extra",
		"env/a/legacy", dir + "/transformer.yaml", "env/a/shared",
	}; !slices.Equal(got, want) {
		t.Errorf("Named = %q, want %q", got, want)
	}
}

// An entry is local unless it is remote in one of the forms kustomize fetches.
func TestLocal(t *testing.T) {
	for entry, want := range map[string]bool{
		"../base":                           true,
		"./overlay":                         true,
		"base":                              true,
		"overlays/prod.d":                   true,
		"transformer.yaml":                  true,
		"https://github.com/org/repo//base": false,
		"github.com/org/repo/base":          false,
		"github.com/org/repo//base?ref=v1":  false,
		"git@github.com:org/repo.git//base": false,
		"git::https://example.com/repo.git": false,
		"repo//base":                        false,
	} {
		if got := local(entry); got != want {
			t.Errorf("local(%q) = %v, want %v", entry, got, want)
		}
	}
}
