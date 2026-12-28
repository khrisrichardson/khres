// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

func TestApplyPathOverrides_UpdatesField(t *testing.T) {
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-app
spec:
  image: old-image`
	node := yaml.MustParse(manifest)

	// Test using the generic string type
	e := &transform.BaseEngine[string]{
		Paths: []string{"spec.image"},
		Status: &version.Status[string]{
			Resolved: &version.Version[string]{
				Value: "v5.0.0",
			},
		},
	}

	err := e.ApplyPathOverrides([]*yaml.RNode{node})
	require.NoError(t, err)

	assert.Contains(t, node.MustString(), "image: v5.0.0")
}
