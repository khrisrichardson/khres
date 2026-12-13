// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/providertest"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

func TestDateTagVersion(t *testing.T) {
	for tag, want := range map[string]string{
		dateTag:      "2026.6.11",
		"2026_06_11": "2026.6.11",
		"2026_13_01": "",
		"2026_06_32": "",
		"2026-06-11": "",
		"v1.2.3":     "",
	} {
		got := ""
		if sv := dateTagVersion(tag); sv != nil {
			got = sv.String()
		}

		assert.Equal(t, want, got, tag)
	}
}

func TestPrefixedTagVersion(t *testing.T) {
	for tag, want := range map[string]string{
		chartTag:                chartVersion,
		"router@0.321.2":        "0.321.2",
		"version/2026.5.3":      "2026.5.3",
		"@org/pkg@1.2.3":        "1.2.3",
		"go1.22.3":              "1.22.3",
		"controller-v1.0.0-rc1": "v1.0.0-rc1",
		"release":               "",
		"main":                  "",
		"latest-stable":         "",
		"weekly.2011-11-09":     "",
		"weekly.2010-12-15.1":   "",
		"k8s-1.2.3":             "",
		"release.r60":           "",
		"chart-7":               "",
		"go1.27rc1":             "",
	} {
		got, sv := prefixedTagVersion(tag)
		assert.Equal(t, want, got, tag)
		assert.Equal(t, want != "", sv != nil, tag)
	}
}

func TestUsesDefaultSemVer(t *testing.T) {
	def := v1alpha1.NewVirtualTransformer("https://example.invalid/org/repo.git")
	assert.True(t, usesDefaultSemVer(def))

	custom := v1alpha1.NewVirtualTransformer("https://example.invalid/org/repo.git")
	custom.Spec.Filter.RegExp.Expr = `^chart-`
	assert.False(t, usesDefaultSemVer(custom), "an explicit filter")

	numerical := v1alpha1.NewVirtualTransformer("https://example.invalid/org/repo.git")
	numerical.Spec.Policy = &version.Policy{Numerical: &version.Numerical{}}
	assert.False(t, usesDefaultSemVer(numerical), "a policy other than SemVer")

	templated := v1alpha1.NewVirtualTransformer("https://example.invalid/org/repo.git")
	templated.Spec.Policy.SemVer.Template = "{{.major}}"
	assert.False(t, usesDefaultSemVer(templated), "a SemVer template")
}

func tags(names ...string) []*provider.GitMetadata {
	out := make([]*provider.GitMetadata, len(names))
	for i, n := range names {
		out[i] = &provider.GitMetadata{Ref: providertest.NewRef("refs/tags/"+n, strings.Repeat("a", 40))}
	}

	return out
}

func TestResolveFromTagNames(t *testing.T) {
	tests := []struct {
		name             string
		tags             []string
		constraints      string
		resolved, latest string
	}{
		{
			name:     "prefixed tags, newest stable",
			tags:     []string{"helm-chart-4.11.0", chartTag, "helm-chart-4.13.0-beta.1"},
			resolved: chartVersion, latest: "4.13.0-beta.1",
		},
		{
			name:        "constraints bound the winner, not the latest",
			tags:        []string{"helm-chart-4.11.0", chartTag},
			constraints: "< 4.12.0",
			resolved:    "4.11.0", latest: chartVersion,
		},
		{
			name:     "dated tags keep their names",
			tags:     []string{"2026_05_01.1111111", dateTag},
			resolved: dateTag, latest: dateTag,
		},
		{
			name:     "only pre-releases: the newest wins under *",
			tags:     []string{"chart-1.0.0-rc.1", "chart-1.0.0-rc.2"},
			resolved: "1.0.0-rc.2", latest: "1.0.0-rc.2",
		},
		{name: "only pre-releases, constrained", tags: []string{"chart-1.0.0-rc.1"}, constraints: "^1"},
		{name: "no versions in the names", tags: []string{"main", "release"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolved, latest, err := resolveFromTagNames(tags(tt.tags...), tt.constraints)
			require.NoError(t, err)

			if tt.resolved == "" {
				assert.Nil(t, resolved)

				return
			}

			require.NotNil(t, resolved)
			assert.Equal(t, tt.resolved, resolved.Value)
			assert.Equal(t, tt.latest, latest.Value)
		})
	}

	_, _, err := resolveFromTagNames(tags("chart-1.0.0"), ">>1")
	assert.ErrorContains(t, err, `constraints ">>1"`)
}
