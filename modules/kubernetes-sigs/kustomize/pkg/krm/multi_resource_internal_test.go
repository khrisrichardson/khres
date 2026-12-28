// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/kio"
)

func TestNewIndex_MultiResource(t *testing.T) {
	// 1. Setup: A single string containing multiple YAML documents
	manifests := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: cm-1
  namespace: default
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: deploy-1
  namespace: prod
`
	// 2. Use kio.ByteReader to parse multiple RNodes
	reader := &kio.ByteReader{Reader: strings.NewReader(manifests)}
	nodes, err := reader.Read()
	require.NoError(t, err)
	require.Len(t, nodes, 2, "Should have parsed exactly two resources")

	// 3. Build the index
	idx := NewIndex(nodes)

	// 4. Verify Indexing logic across documents
	t.Run("By Name", func(t *testing.T) {
		assert.NotEmpty(t, idx.ByName["cm-1"])
		assert.NotEmpty(t, idx.ByName["deploy-1"])
	})

	t.Run("By Namespace", func(t *testing.T) {
		assert.Len(t, idx.ByNamespace["default"], 1)
		assert.Len(t, idx.ByNamespace[nsProd], 1)
	})

	t.Run("By GVK Name", func(t *testing.T) {
		// Verify core type (v1) indexing
		_, ok := idx.Get(versionV1, kindConfigMap, "cm-1")
		assert.True(t, ok, "Should find cm-1 via O(1) GVK lookup")

		// Verify apps type (apps/v1) indexing
		_, ok = idx.Get("apps/v1", kindDeployment, "deploy-1")
		assert.True(t, ok, "Should find deploy-1 via O(1) GVK lookup")
	})
}
