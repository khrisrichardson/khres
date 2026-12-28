// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestBatchProcessor_Idempotency(t *testing.T) {
	manifest := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: idempotent-cm
  annotations:
    config.kubernetes.io/path: cm.yaml
# kpt-set: ${https://github.com/org/repo}
data:
  version: "1"
`
	ctx := context.Background()
	rl := &framework.ResourceList{
		Items: []*yaml.RNode{yaml.MustParse(manifest)},
	}

	// 1. First Pass: Performs the actual mutation from "1" to "2"
	p := &mockProcessor{resolvedValue: "2", supportedHosts: []string{testHost}}
	err := p.Process(ctx, rl)
	require.NoError(t, err)

	firstOutput := rl.Items[0].MustString()
	assert.Contains(t, firstOutput, `version: "2"`)

	// 2. Second Pass: Should detect the value is already "2" and do nothing
	err = p.Process(ctx, rl)
	require.NoError(t, err)

	secondOutput := rl.Items[0].MustString()

	// 3. Byte-for-byte check ensures no style drift (quotes, spacing, etc.)
	assert.Equal(t, firstOutput, secondOutput, "second pass must not modify YAML AST or style")
}
