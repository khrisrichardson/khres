// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestPipeline_BlockedHost(t *testing.T) {
	// 1. Setup Input: A manifest with a URL NOT in the whitelist
	input := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: blocked-config
# kpt-set: ${https://malicious-site.com/org/repo}
data:
  version: "1"
`
	// 2. Processor only trusts github.com
	p := &mockProcessor{
		resolvedValue:  "2",
		supportedHosts: []string{testHost},
	}

	out := &bytes.Buffer{}
	err := kio.Pipeline{
		Inputs:  []kio.Reader{&kio.ByteReader{Reader: bytes.NewBufferString(input)}},
		Outputs: []kio.Writer{&kio.ByteWriter{Writer: out}},
		Filters: []kio.Filter{kio.FilterFunc(func(items []*yaml.RNode) ([]*yaml.RNode, error) {
			rl := &framework.ResourceList{Items: items}
			_ = p.Process(context.Background(), rl)

			return rl.Items, nil
		})},
	}.Execute()

	require.NoError(t, err)

	// 3. Verify Output: The 'version' field should NOT be changed
	result := out.String()
	assert.Contains(t, result, `version: "1"`)
	assert.NotContains(t, result, `version: "2"`)
}

func TestPipeline_Integration(t *testing.T) {
	// 1. Setup Input: A manifest with a discovery comment
	input := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: my-config
  annotations:
    config.kubernetes.io/path: cm.yaml
# kpt-set: ${https://github.com/org/repo}
data:
  version: "1"
`
	// 2. Mock a minimal Processor
	// In a real test, you'd use your BatchProcessor with a mocked Fetcher
	p := &mockProcessor{
		resolvedValue:  "2",
		supportedHosts: []string{testHost},
	}

	out := &bytes.Buffer{}
	err := kio.Pipeline{
		Inputs:  []kio.Reader{&kio.ByteReader{Reader: bytes.NewBufferString(input)}},
		Outputs: []kio.Writer{&kio.ByteWriter{Writer: out}},
		Filters: []kio.Filter{kio.FilterFunc(func(items []*yaml.RNode) ([]*yaml.RNode, error) {
			// This matches the logic in your framework.go
			rl := &framework.ResourceList{Items: items}
			if err := p.Process(context.Background(), rl); err != nil {
				return nil, err
			}

			return rl.Items, nil
		})},
	}.Execute()

	require.NoError(t, err)

	// 3. Verify Output: The 'version' field should be updated to "2"
	result := out.String()
	assert.Contains(t, result, `version: "2"`)
	assert.Contains(t, result, `config.kubernetes.io/path: cm.yaml`)
}
