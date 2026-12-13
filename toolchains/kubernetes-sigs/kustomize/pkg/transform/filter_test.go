// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

type ref struct{ name string }

func refName(r ref) string { return r.name }

func TestFilterCandidates(t *testing.T) {
	candidates := []ref{{tagV100}, {tagV110}, {"release-2"}, {tagV110}}

	tests := []struct {
		name   string
		filter *version.Filter
		re     *regexp.Regexp
		want   []ref
	}{
		{name: "no filter returns input", want: candidates},
		{name: "empty filter returns input", filter: &version.Filter{}, want: candidates},
		{
			name:   "empty equals value returns input",
			filter: &version.Filter{Equals: &version.Equals{}},
			want:   candidates,
		},
		{
			name: "regex keeps matches in order",
			re:   regexp.MustCompile(`^v1\.`),
			want: []ref{{tagV100}, {tagV110}, {tagV110}},
		},
		{
			name: "regex with no match",
			re:   regexp.MustCompile(`^nope$`),
			want: nil,
		},
		{
			name:   "equals keeps first exact match only",
			filter: &version.Filter{Equals: &version.Equals{Value: tagV110}},
			want:   []ref{{tagV110}},
		},
		{
			name:   "equals is exact, not prefix",
			filter: &version.Filter{Equals: &version.Equals{Value: refV1}},
			want:   nil,
		},
		{
			name:   "regex wins over equals",
			filter: &version.Filter{Equals: &version.Equals{Value: tagV100}},
			re:     regexp.MustCompile(`release`),
			want:   []ref{{"release-2"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FilterCandidates(candidates, refName, tt.filter, tt.re)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestApplyPathOverrides_EdgeCases(t *testing.T) {
	manifest := `apiVersion: v1
kind: ConfigMap
metadata:
  name: cm
  annotations:
    example.com/version: old
data:
  a: old
  b: old
`

	t.Run("missing path fails, and creates nothing", func(t *testing.T) {
		node := yaml.MustParse(manifest)
		e := &BaseEngine[string]{
			Name:  "eng",
			Paths: []string{"data.missing.deep"},
			Status: &version.Status[string]{
				Resolved: &version.Version[string]{Value: valueNew},
			},
		}
		err := e.ApplyPathOverrides([]*yaml.RNode{node})
		require.ErrorContains(t, err, "has no field data.missing.deep")
		assert.NotContains(t, node.MustString(), "missing", "Lookup must not create fields")
	})

	t.Run("bracketed key with dots", func(t *testing.T) {
		node := yaml.MustParse(manifest)
		e := &BaseEngine[string]{
			Paths: []string{"metadata.annotations.[example.com/version]"},
			Status: &version.Status[string]{
				Resolved: &version.Version[string]{Value: valueNew},
			},
		}
		require.NoError(t, e.ApplyPathOverrides([]*yaml.RNode{node}))
		assert.Equal(t, valueNew, node.GetAnnotations()["example.com/version"])
	})

	t.Run("every target updated", func(t *testing.T) {
		n1, n2 := yaml.MustParse(manifest), yaml.MustParse(manifest)
		e := &BaseEngine[string]{
			Paths:  []string{pathDataA},
			Status: &version.Status[string]{Resolved: &version.Version[string]{Value: "z"}},
		}
		require.NoError(t, e.ApplyPathOverrides([]*yaml.RNode{n1, n2}))
		assert.Contains(t, n1.MustString(), "a: z")
		assert.Contains(t, n2.MustString(), "a: z")
	})

	t.Run("no paths is a no-op", func(t *testing.T) {
		resolved := &version.Status[string]{Resolved: &version.Version[string]{Value: "z"}}
		e := &BaseEngine[string]{Status: resolved}
		node := yaml.MustParse(manifest)
		before := node.MustString()
		require.NoError(t, e.ApplyPathOverrides([]*yaml.RNode{node}))
		assert.Equal(t, before, node.MustString())
	})

	t.Run("paths with no resolution fail, and change nothing", func(t *testing.T) {
		for _, e := range []*BaseEngine[string]{
			{Paths: []string{pathDataA}},
			{Paths: []string{pathDataA}, Status: &version.Status[string]{}},
		} {
			node := yaml.MustParse(manifest)
			before := node.MustString()
			require.Error(t, e.ApplyPathOverrides([]*yaml.RNode{node}))
			assert.Equal(t, before, node.MustString())
		}
	})
}
