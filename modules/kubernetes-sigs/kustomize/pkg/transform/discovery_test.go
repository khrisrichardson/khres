// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestDiscovery_EdgeCases(t *testing.T) {
	d := NewDiscovery([]string{testHost}, nil)

	tests := []struct {
		name     string
		manifest string
		want     []string
	}{
		{
			name: "All three comment types on one node",
			manifest: `
# ${https://github.com}
apiVersion: v1 # ${https://github.com}
# ${https://github.com}
kind: ConfigMap
metadata:
  name: test
`,
			want: []string{testRepoURL, testRepoURL, testRepoURL},
		},
		{
			name: "Non-ASCII characters in surrounding comments",
			//nolint:gosmopolitan // the Han characters are what is tested
			manifest: `
# 🛠️ Maintenance: ${https://github.com}
# ユーザー設定
apiVersion: v1
kind: ConfigMap
metadata:
  name: non-ascii-test
`,
			want: []string{testRepoURL},
		},
		{
			name: "Nested Discovery in Lists",
			manifest: `
apiVersion: apps/v1
kind: Deployment
spec:
  template:
    spec:
      containers:
      - name: sidecar # ${https://github.com}
      - name: main # ${https://github.com}
`,
			want: []string{testRepoURL, testRepoURL},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := yaml.MustParse(tt.manifest)
			got := d.ScanAST(node.YNode())
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestDiscovery_ScanAST(t *testing.T) {
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-app # ${https://github.com}
spec:
  template:
    spec:
      containers:
      - name: nginx
        # ${https://github.com}
        image: nginx:1.21
`
	d := NewDiscovery([]string{testHost}, nil)
	node, err := yaml.Parse(manifest)
	require.NoError(t, err)

	urls := d.ScanAST(node.YNode())

	assert.Len(t, urls, 2)
	assert.Contains(t, urls, testRepoURL)
}

func TestDiscovery_HostWhitelist(t *testing.T) {
	d := NewDiscovery([]string{testHost, "mycorp.com"}, nil)

	tests := []struct {
		name    string
		comment string
		want    string
	}{
		{
			name:    "Allowed GitHub",
			comment: "# ${https://github.com}",
			want:    testRepoURL,
		},
		{
			name:    "Allowed Internal GitLab",
			comment: "# ${https://mycorp.com}",
			want:    "https://mycorp.com",
		},
		{
			name:    "Blocked Public GitLab",
			comment: "# ${https://gitlab.com}",
			want:    "",
		},
		{
			name:    "Allowed host in another case",
			comment: "# ${https://GitHub.com/org/repo}",
			want:    "https://GitHub.com/org/repo",
		},
		{
			name:    "Malformed Pattern",
			comment: "# https://github.com",
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var want []string
			if tt.want != "" {
				want = []string{tt.want}
			}

			assert.Equal(t, want, d.extractURLs(tt.comment))
		})
	}
}
