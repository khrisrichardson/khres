// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
)

// The checks of kustomizations examine those: a workspace with no KRM function
// is checked, and one with no kustomization refused, whatever functions it has.
func TestKustomizationsAreExamined(t *testing.T) {
	kustomizations := tree.Files{
		"app/kustomization.yaml": "resources:\n- service.yaml\n",
		"app/service.yaml":       "kind: Service\n",
	}
	functions := tree.Files{
		"format/go.mod":  "module example.com/format\n",
		"format/main.go": "package main\n\nimport \"" + krmfunction.Framework + "\"\n",
	}

	roots, err := discovery.Collection(rootsFiles.Collection)
	if err != nil {
		t.Fatal(err)
	}

	for check, inputs := range map[string][]string{
		"roots":        slices.Concat(rootsFiles.Inputs, roots.Within),
		"base-patches": basePatchesFiles.Inputs,
	} {
		for name, c := range map[string]struct {
			source  tree.Files
			refused bool
		}{
			"no function":      {kustomizations, false},
			"no kustomization": {functions, true},
		} {
			_, _, err := discovery.Resolve(t.Context(), model.Files{Inputs: inputs},
				func(model.Files) tree.Tree { return c.source })

			var refusal *discovery.ExaminedNothingError
			if errors.As(err, &refusal) != c.refused || !c.refused && err != nil {
				t.Errorf("%s with %s = %v, want refused %t", check, name, err, c.refused)
			}
		}
	}
}

// Each root the setting leaves out is named, whether or not dagger.toml has left
// it out of the roots found, and when no other root is left. A directory that holds
// no root is refused, by the check of Nothing where the workspace has none to build.
func TestOwnRoots(t *testing.T) {
	const own, fleet, gone, file = "app", "fleet", "gone", "/kustomization.yaml"

	none := []string{collection.Nothing}
	both := tree.Files{
		own + file:   "",
		fleet + file: "",
	}
	one := tree.Files{fleet + file: ""}

	for name, c := range map[string]struct {
		root      tree.Files
		paths     []string
		elsewhere []string
		want      []string
		says      string // what the one line of what is left out names
		fails     bool
	}{
		"no setting":          {root: both, paths: []string{own, fleet}, want: []string{own, fleet}},
		"no setting, no root": {root: tree.Files{}, paths: none, want: none},
		"by setting alone":    {both, []string{own, fleet}, []string{fleet}, []string{own}, fleet, false},
		"by dagger.toml too":  {both, []string{own}, []string{fleet}, []string{own}, fleet, false},
		"every root":          {one, none, []string{fleet}, none, fleet, false},
		"no such root":        {both, []string{own, fleet}, []string{gone}, nil, "", true},
		"no root at all":      {tree.Files{}, none, []string{gone}, none, gone, false},
	} {
		got, left, err := ownRoots(t.Context(), c.root, c.paths, c.elsewhere)
		if (err != nil) != c.fails || !slices.Equal(got, c.want) {
			t.Errorf("%s: roots %q, %v, want %q", name, got, err, c.want)
		}

		if (c.says == "") != (len(left) == 0) || len(left) > 1 ||
			len(left) == 1 && !strings.Contains(left[0], `"`+c.says+`"`) {
			t.Errorf("%s: left out %q, want one line naming %q", name, left, c.says)
		}
	}
}
