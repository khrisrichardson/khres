// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

func TestIndex_MalformedYAMLResilience(t *testing.T) {
	tests := []struct {
		name     string
		manifest string
	}{
		{
			name: "Duplicate Keys",
			manifest: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: selector-test
  name: duplicate-name
`,
		},
		{
			name: "Missing Values",
			manifest: `
apiVersion: v1
kind: ConfigMap
metadata:
  name:
`,
		},
		{
			name: "Invalid Indentation",
			manifest: `
apiVersion: v1
kind: ConfigMap
  metadata:
name: indented-wrong
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// kyaml's Parse can be sensitive.
			// We want to ensure our Indexer handles the resulting RNodes
			// or the parse error without panicking.
			node, err := yaml.Parse(tt.manifest)
			if err != nil {
				// Failing to parse is a valid resilience outcome
				// if we handle the error gracefully in the pipeline.
				return
			}

			// If kyaml recovers and returns a node, ensure Indexing doesn't crash.
			assert.NotPanics(t, func() {
				_ = krm.NewIndex([]*yaml.RNode{node})
			})
		})
	}
}
