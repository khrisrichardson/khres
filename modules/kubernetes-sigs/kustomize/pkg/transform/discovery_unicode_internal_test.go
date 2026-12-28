// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestDiscovery_UnicodeComments(t *testing.T) {
	// A manifest with a variety of non-ASCII characters in comments
	//nolint:gosmopolitan // the Han characters are what is tested
	manifest := `
# 🛠️ Maintenance: ${https://github.com/foo/bar}
apiVersion: v1
kind: ConfigMap
metadata:
  name: unicode-test # こんにちは ${https://github.com/foo/baz}
# 你好
# 안녕하세요
# ${https://github.com/foo/qux}
data:
  key: value
`
	d := NewDiscovery([]string{testHost}, nil)
	node, err := yaml.Parse(manifest)
	require.NoError(t, err)

	// Scan for URLs
	urls := d.ScanAST(node.YNode())

	// Verify all three URLs were found despite the non-ASCII noise
	assert.Len(t, urls, 3)
	assert.Contains(t, urls, "https://github.com/foo/bar")
	assert.Contains(t, urls, "https://github.com/foo/baz")
	assert.Contains(t, urls, "https://github.com/foo/qux")
}

func TestDiscovery_RegexSafety(t *testing.T) {
	d := NewDiscovery([]string{testHost}, nil)

	// Multibyte characters in the path are captured; glued to the host they make
	// another host, which the allowlist rejects.
	assert.Equal(t, []string{"https://github.com/org/🚀"},
		d.extractURLs("# 🚀 Deploy: ${https://github.com/org/🚀}"))
	assert.Empty(t, d.extractURLs("# 🚀 Deploy: ${https://github.com🚀}"))
}
