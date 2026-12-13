// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestDiscovery_MultiResource(t *testing.T) {
	// 1. Setup: A single ConfigMap with two different discovery URLs
	manifest := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: multi-discovery-cm
# kpt-set: ${https://github.com/foo/bar}
data:
  app-version: "1.0.0"
# kpt-set: ${https://github.com/foo/baz}
  lib-version: "0.5.0"
`
	node := yaml.MustParse(manifest)
	nodes := []*yaml.RNode{node}

	// Index for lookups
	idx := krm.NewIndex(nodes)

	// 2. Discover URLs
	d := NewDiscovery([]string{testHost}, nil)
	urls := d.ScanAST(node.YNode())
	require.Len(t, urls, 2, "Should discover both URLs in the manifest")

	// 3. Process each discovered URL with its own engine
	resolutions := map[string]string{
		"https://github.com/foo/bar": "2.0.0",
		"https://github.com/foo/baz": "0.6.0",
	}

	for _, u := range urls {
		winner := resolutions[u]
		engine := &BaseEngine[string]{
			Name:  u,
			Index: idx,
			Paths: []string{getFieldNameForURL(u)},
			Status: &version.Status[string]{
				Resolved: &version.Version[string]{Value: winner, Data: winner},
			},
		}

		err := engine.ApplyPathOverrides(nodes)
		require.NoError(t, err)
	}

	// 4. Verify both fields were updated correctly on the target node
	finalYAML := node.MustString()
	assert.Contains(t, finalYAML, `app-version: "2.0.0"`)
	assert.Contains(t, finalYAML, `lib-version: "0.6.0"`)
}

// getFieldNameForURL returns the field this test sets for url.
func getFieldNameForURL(url string) string {
	if url == "https://github.com/foo/bar" {
		return "data.app-version"
	}

	return "data.lib-version"
}
