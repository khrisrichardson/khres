// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestIndex_NamespaceIsolation(t *testing.T) {
	// 1. Setup: One resource in 'prod', one in 'dev'
	manifests := []string{
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: app-conf\n  namespace: prod\n",
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: app-conf\n  namespace: dev\n",
	}

	nodes := make([]*yaml.RNode, 0, len(manifests))
	for _, m := range manifests {
		nodes = append(nodes, yaml.MustParse(m))
	}

	idx := NewIndex(nodes)

	// 2. Scenario: Select 'app-conf' but ONLY in 'prod'
	selector := []TargetSelector{
		{
			Name:      "app-conf",
			Namespace: nsProd,
		},
	}

	matched := idx.SelectTargets(selector, nodes)

	// 3. Assertions
	assert.Len(t, matched, 1, "Should only match the resource in the specific namespace")
	meta, _ := matched[0].GetMeta()
	assert.Equal(t, nsProd, meta.Namespace)
}
