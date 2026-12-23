// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"testing"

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
