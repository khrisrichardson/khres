// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm_test

import (
	"slices"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/resid"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// FuzzIndex checks that a resource whose metadata reads is found by its own
// apiVersion, kind and name, by its name, and by its namespace, and that one
// whose metadata does not read is left out rather than failing the index.
func FuzzIndex(f *testing.F) {
	for _, seed := range []string{
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: test",
		"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  namespace: prod",
		"metadata:\n  name: no-gvk",
		"---",
		"{invalid-json",
		"key: [unclosed-bracket",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, data string) {
		node, err := yaml.Parse(data)
		if err != nil {
			return
		}

		idx := krm.NewIndex([]*yaml.RNode{node})

		meta, err := node.GetMeta()
		if err != nil {
			if len(idx.ByGVKName) != 0 || len(idx.ByName) != 0 {
				t.Errorf("indexed %q, whose metadata does not read: %v", data, err)
			}

			return
		}

		gvk := resid.GvkFromNode(node)
		if got, ok := idx.Get(gvk.ApiVersion(), gvk.Kind, meta.Name); !ok || got != node {
			t.Errorf("Get(%q, %q, %q) of %q = %v, %v; want the resource",
				gvk.ApiVersion(), gvk.Kind, meta.Name, data, got, ok)
		}

		if !slices.Contains(idx.FindByName(meta.Name), node) {
			t.Errorf("FindByName(%q) of %q misses the resource", meta.Name, data)
		}

		if meta.Namespace != "" && !slices.Contains(idx.ByNamespace[meta.Namespace], node) {
			t.Errorf("ByNamespace[%q] of %q misses the resource", meta.Namespace, data)
		}
	})
}
