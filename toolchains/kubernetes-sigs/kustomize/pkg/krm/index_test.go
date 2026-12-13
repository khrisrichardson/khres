// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

const indexFixture = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: prod
  labels:
    app: web
  annotations:
    config.kubernetes.io/path: web.yaml
---
apiVersion: v1
kind: Service
metadata:
  name: web
  namespace: prod
  labels:
    app: web
  annotations:
    config.kubernetes.io/path: web.yaml
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: settings
  labels:
    app: other
  annotations:
    config.kubernetes.io/path: settings.yaml
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: unannotated
`

func readFixture(t *testing.T) []*yaml.RNode {
	t.Helper()

	nodes, err := (&kio.ByteReader{
		Reader:                strings.NewReader(indexFixture),
		OmitReaderAnnotations: true,
	}).Read()
	require.NoError(t, err)
	require.Len(t, nodes, 4)

	return nodes
}

func names(t *testing.T, nodes []*yaml.RNode) []string {
	t.Helper()

	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.GetKind()+"/"+n.GetName())
	}

	return out
}

func TestNewIndex_Tables(t *testing.T) {
	nodes := readFixture(t)
	idx := NewIndex(nodes)

	assert.Len(t, idx.ByGVKName, 4)
	assert.Equal(t, []string{idDeploymentWeb, idServiceWeb}, names(t, idx.FindByName(nameWeb)))
	assert.Equal(t,
		[]string{idDeploymentWeb, idServiceWeb}, names(t, idx.FindByPath(fileWeb)))
	assert.Equal(t, []string{idConfigMapSettings}, names(t, idx.FindByPath("settings.yaml")))
	assert.Len(t, idx.ByNamespace[nsProd], 2)
	assert.NotContains(t, idx.ByNamespace, "", "resources without namespace are not indexed")
	assert.Len(t, idx.ByPath, 2, "resources without a path annotation are not indexed by path")

	assert.Empty(t, idx.FindByName("missing"))
	assert.Empty(t, idx.FindByPath("missing.yaml"))

	got, ok := idx.Get(versionV1, kindService, nameWeb)
	require.True(t, ok)
	assert.Equal(t, kindService, got.GetKind())

	_, ok = idx.Get("apps/v1", kindService, nameWeb)
	assert.False(t, ok, "Get is keyed by the exact apiVersion")
}

func TestNewIndex_SkipsMalformed(t *testing.T) {
	good := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: ok\n")
	scalar := yaml.NewScalarRNode("just a string")
	list := yaml.NewListRNode("a", "b")

	idx := NewIndex([]*yaml.RNode{scalar, good, list})

	assert.Len(t, idx.ByGVKName, 1)
	_, ok := idx.Get(versionV1, kindConfigMap, "ok")
	assert.True(t, ok)
}

func TestNewIndex_Empty(t *testing.T) {
	idx := NewIndex(nil)
	require.NotNil(t, idx)
	assert.Empty(t, idx.ByGVKName)
	assert.Empty(t, idx.SelectTargets([]TargetSelector{{}}, nil))
}

func TestNewIndex_DuplicateGVKNameLastWins(t *testing.T) {
	a := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: dup\n" +
		"  namespace: a\n")
	b := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: dup\n" +
		"  namespace: b\n")

	idx := NewIndex([]*yaml.RNode{a, b})

	got, ok := idx.Get(versionV1, kindConfigMap, "dup")
	require.True(t, ok)
	assert.Equal(t, "b", got.GetNamespace())
	assert.Len(t, idx.FindByName("dup"), 2)
}

func TestIndex_SelectTargets(t *testing.T) {
	nodes := readFixture(t)
	idx := NewIndex(nodes)

	tests := []struct {
		name      string
		selectors []TargetSelector
		want      []string
	}{
		{name: "no selectors", selectors: nil, want: []string{}},
		{
			name:      "path only uses path table",
			selectors: []TargetSelector{{Path: fileWeb}},
			want:      []string{idDeploymentWeb, idServiceWeb},
		},
		{
			name:      "unknown path",
			selectors: []TargetSelector{{Path: "nope.yaml"}},
			want:      []string{},
		},
		{
			name: "full gvk and name",
			selectors: []TargetSelector{{
				Gvk: GVK{Version: versionV1, Kind: kindService}, Name: nameWeb,
			}},
			want: []string{idServiceWeb},
		},
		{
			name: "gvk and name miss",
			selectors: []TargetSelector{{
				Gvk: GVK{Version: versionV1, Kind: kindService}, Name: "absent",
			}},
			want: []string{},
		},
		{
			name: "gvk and name narrowed then filtered by namespace",
			selectors: []TargetSelector{{
				Gvk: GVK{Group: groupApps, Version: versionV1, Kind: kindDeployment}, Name: nameWeb,
				Namespace: nsDev,
			}},
			want: []string{},
		},
		{
			name:      "path plus name still filters",
			selectors: []TargetSelector{{Path: fileWeb, Name: "settings"}},
			want:      []string{},
		},
		{
			name:      "label selector scans all items",
			selectors: []TargetSelector{{LabelSelector: selAppWeb}},
			want:      []string{idDeploymentWeb, idServiceWeb},
		},
		{
			name:      "kind only scans all items",
			selectors: []TargetSelector{{Gvk: GVK{Kind: kindConfigMap}}},
			want:      []string{idConfigMapSettings, "ConfigMap/unannotated"},
		},
		{
			name: "overlapping selectors deduplicated in first-seen order",
			selectors: []TargetSelector{
				{Name: nameWeb, Gvk: GVK{Version: versionV1, Kind: kindService}},
				{Path: fileWeb},
				{LabelSelector: "app"},
			},
			want: []string{
				idServiceWeb, idDeploymentWeb, idConfigMapSettings,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := idx.SelectTargets(tt.selectors, nodes)
			assert.Equal(t, tt.want, names(t, got))
		})
	}
}

// TestIndex_SelectTargets_PartialGVKWithName checks that the index fast path
// agrees with TargetSelector.Matches when the selector gives a kind and name
// but not the full group/version.
func TestIndex_SelectTargets_PartialGVKWithName(t *testing.T) {
	nodes := readFixture(t)
	idx := NewIndex(nodes)
	ts := TargetSelector{Gvk: GVK{Kind: kindDeployment}, Name: nameWeb}

	require.True(t, ts.Matches(idx.FindByName(nameWeb)[0]))
	got := idx.SelectTargets([]TargetSelector{ts}, nodes)
	assert.Equal(t, []string{idDeploymentWeb}, names(t, got))
}
