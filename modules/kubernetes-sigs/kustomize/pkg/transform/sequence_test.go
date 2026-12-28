// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

func TestApplyPathOverrides_SequenceIndex(t *testing.T) {
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: sidecar-app
spec:
  template:
    spec:
      containers:
      - name: main
        image: nginx:1.19
      - name: sidecar
        image: vault:1.5
`
	node := yaml.MustParse(manifest)
	idx := krm.NewIndex([]*yaml.RNode{node})

	targetNode, ok := idx.ByGVKName["apps/v1/Deployment/sidecar-app"]
	require.True(t, ok)

	e := &transform.BaseEngine[string]{
		// .1. targets the second container in the list
		Paths: []string{"spec.template.spec.containers.1.image"},
		Status: &version.Status[string]{
			Resolved: &version.Version[string]{Value: "vault:1.8"},
		},
	}

	err := e.ApplyPathOverrides([]*yaml.RNode{targetNode})
	require.NoError(t, err)

	updated := targetNode.MustString()
	assert.Contains(t, updated, "image: vault:1.8")  // Sidecar updated
	assert.Contains(t, updated, "image: nginx:1.19") // Main remains 1.19
}
