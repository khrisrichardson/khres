// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/resid"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

const selectorFixture = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: prod
  labels:
    app: web
    tier: frontend
  annotations:
    config.kubernetes.io/path: apps/web.yaml
    team: platform
`

func TestGVK_APIVersion(t *testing.T) {
	assert.Equal(t, "apps/v1", GVK{Group: groupApps, Version: versionV1}.APIVersion())
	assert.Equal(t, versionV1, GVK{Version: versionV1}.APIVersion())
	assert.Empty(t, GVK{Kind: kindConfigMap}.APIVersion())
}

func TestGVK_ToResid(t *testing.T) {
	g := GVK{Group: groupApps, Version: versionV1, Kind: kindDeployment}
	assert.Equal(t, resid.Gvk{Group: groupApps, Version: versionV1, Kind: kindDeployment}, g.ToResid())
}

func TestTargetSelector_Matches(t *testing.T) {
	node := yaml.MustParse(selectorFixture)

	tests := []struct {
		name string
		ts   TargetSelector
		want bool
	}{
		{name: "empty selector matches everything", ts: TargetSelector{}, want: true},
		{name: "path match", ts: TargetSelector{Path: fileAppsWeb}, want: true},
		{name: "path mismatch", ts: TargetSelector{Path: "other.yaml"}, want: false},
		{
			name: "full gvk match",
			ts:   TargetSelector{Gvk: GVK{Group: groupApps, Version: versionV1, Kind: kindDeployment}},
			want: true,
		},
		{name: "kind only match", ts: TargetSelector{Gvk: GVK{Kind: kindDeployment}}, want: true},
		{name: "kind mismatch", ts: TargetSelector{Gvk: GVK{Kind: kindService}}, want: false},
		{
			name: "group mismatch",
			ts:   TargetSelector{Gvk: GVK{Group: "batch", Kind: kindDeployment}},
			want: false,
		},
		{
			name: "gvk without kind is ignored",
			ts:   TargetSelector{Gvk: GVK{Group: "batch", Version: "v9"}},
			want: true,
		},
		{name: "name match", ts: TargetSelector{Name: nameWeb}, want: true},
		{name: "name mismatch", ts: TargetSelector{Name: "api"}, want: false},
		{name: "namespace match", ts: TargetSelector{Namespace: nsProd}, want: true},
		{name: "namespace mismatch", ts: TargetSelector{Namespace: nsDev}, want: false},
		{name: "label equality", ts: TargetSelector{LabelSelector: selAppWeb}, want: true},
		{
			name: "label set-based",
			ts:   TargetSelector{LabelSelector: "tier in (frontend,backend),app"},
			want: true,
		},
		{name: "label mismatch", ts: TargetSelector{LabelSelector: "app=api"}, want: false},
		{name: "label not-exists", ts: TargetSelector{LabelSelector: "!tier"}, want: false},
		{name: "invalid label selector", ts: TargetSelector{LabelSelector: "a in ("}, want: false},
		{
			name: "annotation match",
			ts:   TargetSelector{AnnotationSelector: "team=platform"},
			want: true,
		},
		{
			name: "annotation mismatch",
			ts:   TargetSelector{AnnotationSelector: "team=data"},
			want: false,
		},
		{
			name: "invalid annotation selector",
			ts:   TargetSelector{AnnotationSelector: "=="},
			want: false,
		},
		{
			name: "all criteria must hold",
			ts: TargetSelector{
				Path:          fileAppsWeb,
				Gvk:           GVK{Kind: kindDeployment},
				Name:          nameWeb,
				Namespace:     nsDev,
				LabelSelector: selAppWeb,
			},
			want: false,
		},
		{
			name: "all criteria hold",
			ts: TargetSelector{
				Path:               fileAppsWeb,
				Gvk:                GVK{Group: groupApps, Version: versionV1, Kind: kindDeployment},
				Name:               nameWeb,
				Namespace:          nsProd,
				LabelSelector:      selAppWeb,
				AnnotationSelector: "team",
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.ts.Matches(node))
		})
	}
}

func TestTargetSelector_Matches_CoreGroup(t *testing.T) {
	node := yaml.MustParse(manifestCM)

	assert.True(t, (&TargetSelector{Gvk: GVK{Version: versionV1, Kind: kindConfigMap}}).Matches(node))
	assert.False(t, (&TargetSelector{Gvk: GVK{Version: "v2", Kind: kindConfigMap}}).Matches(node))
}

func TestTargetSelector_YAMLRoundTrip(t *testing.T) {
	in := `path: a.yaml
gvk:
  group: apps
  version: v1
  kind: Deployment
name: web
namespace: prod
labelSelector: app=web
annotationSelector: team=platform
`

	var ts TargetSelector
	require.NoError(t, yaml.Unmarshal([]byte(in), &ts))

	assert.Equal(t, TargetSelector{
		Path:               fileA,
		Gvk:                GVK{Group: groupApps, Version: versionV1, Kind: kindDeployment},
		Name:               nameWeb,
		Namespace:          nsProd,
		LabelSelector:      selAppWeb,
		AnnotationSelector: "team=platform",
	}, ts)
}
