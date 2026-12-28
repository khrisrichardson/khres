// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// base and deployment are a base the roots build on, and its resource.
const (
	base       = "env/base"
	deployment = base + "/deployment.yaml"
)

// Each kustomization no other builds on is a root, reading what its build
// reaches and nothing of another root's; with no package contributing to
// BuiltElsewhere, every root is kustomize's.
func TestRoots(t *testing.T) {
	d, err := discovery.Collection(Roots)
	if err != nil {
		t.Fatal(err)
	}

	files := tree.Files{
		"env/a/kustomization.yaml":   "resources:\n- ../base\n",
		"env/b/kustomization.yaml":   "resources:\n- ../base\n- extra.yaml\n",
		base + "/kustomization.yaml": "resources:\n- deployment.yaml\n",
		"lone/kustomization.yml":     "resources:\n- ../env/base/deployment.yaml\n",
	}

	got, err := d.Items(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	fromBase := []string{base + "/**", deployment, deployment + "/**"}

	want := map[string][]string{
		"env/a": append([]string{"env/a/**", base}, fromBase...),
		"env/b": append([]string{
			"env/b/**", "env/b/extra.yaml", "env/b/extra.yaml/**", base,
		}, fromBase...),
		"lone": {deployment, deployment + "/**", "lone/**"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Roots = %q, want %q", got, want)
	}
}

// A build reaches each kustomization once, root's first, and stops at a
// directory that holds none.
func TestReached(t *testing.T) {
	ks := map[string]*Kustomization{
		"a": {Resources: []string{"../b", "../c"}},
		"b": {Resources: []string{"../c", "../raw"}},
		"c": {Resources: []string{"../b"}},
	}

	got := reached("a", func(dir string) (*Kustomization, bool) {
		k, ok := ks[dir]

		return k, ok
	})
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("reached = %q, want %q", got, want)
	}
}
