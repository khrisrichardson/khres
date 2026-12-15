// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/pkg/repository/url"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

func TestDiscovery_Deduplication(t *testing.T) {
	const testPath = "deploy.yaml"

	manifests := []string{
		`
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-1
  annotations:
    config.kubernetes.io/path: ` + testPath + `
data:
  version: v0.0.0 # ${https://github.com}
`,
		`
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app-2
  annotations:
    config.kubernetes.io/path: ` + testPath + `
spec:
  template:
    spec:
      containers:
      - name: trivy
        image: trivy:v0.0.0 # ${https://github.com}
`,
	}

	items := make([]*yaml.RNode, 0, len(manifests))
	for _, m := range manifests {
		node, _ := yaml.Parse(m)
		items = append(items, node)
	}

	idx := krm.NewIndex(items)

	d := ktransform.NewDiscovery([]string{githubHost}, nil)

	foundURLs := make(map[string]bool)

	for _, resources := range idx.ByPath {
		for _, node := range resources {
			urls := d.ScanAST(node.YNode())
			for _, u := range urls {
				foundURLs[u] = true
			}
		}
	}

	assert.Len(t, foundURLs, 1)
	assert.True(t, foundURLs["https://github.com"])
}

func TestGit_Discovery(t *testing.T) {
	const testPath = "config.yaml"

	manifest := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: trivy-config
  annotations:
    config.kubernetes.io/path: ` + testPath + `
data:
  version: v0.0.0 # ${https://github.com/aquasecurity/trivy.git}
`
	node, _ := yaml.Parse(manifest)
	items := []*yaml.RNode{node}
	idx := krm.NewIndex(items)

	d := ktransform.NewDiscovery([]string{githubHost}, nil)

	enginesMap := make(map[string]*GitEngine)

	for path, resources := range idx.ByPath {
		for _, n := range resources {
			urls := d.ScanAST(n.YNode())
			for _, address := range urls {
				if _, exists := enginesMap[address]; !exists {
					vt := v1alpha1.NewVirtualTransformer(address)
					vt.Spec.Targets = []krm.TargetSelector{{Path: path}}
					enginesMap[address] = NewGitEngine(vt, idx)
				}
			}
		}
	}

	assert.Len(t, enginesMap, 1)
	engine, ok := enginesMap["https://github.com/aquasecurity/trivy.git"]
	require.True(t, ok)

	require.Len(t, engine.Config.Spec.Targets, 1)
	assert.Equal(t, testPath, engine.Config.Spec.Targets[0].Path)

	assert.Equal(t, "https://github.com/aquasecurity/trivy.git", engine.Config.Spec.GitRepository.URL)
	assert.Equal(t, "tag", engine.Config.Spec.GitRepository.Ref.Type)
}

func TestNormalizeURL_EdgeCases(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"https://github.com", "https://github.com"},
		{"https://gitlab.com", "https://gitlab.com"},
		{"git@github.com:org/repo.git", "git@github.com:org/repo.git"},
		// ".git" inside a name must not end the URL early
		{"https://gitlab.com/org/registry.git/-/tree/main", "https://gitlab.com/org/registry.git"},
		{"https://github.com/org/registry.gitops/tree/main", "https://github.com/org/registry.gitops"},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.expected, url.NormalizeURL(tt.input), "Input: %s", tt.input)
	}
}

func TestSubpathRegex(t *testing.T) {
	subpath := "cmd/api"
	expr := version.PrefixedSemVerExpr(subpath + "/")
	re := regexp.MustCompile(expr)

	tests := []struct {
		tag     string
		matches bool
	}{
		{"cmd/api/v1.2.3", true},         // Valid match
		{"cmd/api/1.2.3", true},          // Valid match (no 'v')
		{"cmd/apiv1.2.3", false},         // Missing slash
		{"other/cmd/api/v1.2.3", false},  // Wrong prefix
		{"cmd/api-suffix/v1.2.3", false}, // Partial name match
	}

	for _, tt := range tests {
		assert.Equal(t, tt.matches, re.MatchString(tt.tag), "Tag: %s", tt.tag)
	}
}
