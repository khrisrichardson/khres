// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// TestKind_SelectsGitTransformers checks that only Git Transformer resources reach Explicit:
// each document here is invalid as a Transformer, so it gets an error result only if it does.
func TestKind_SelectsGitTransformers(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want bool
	}{
		{"git transformer", "apiVersion: git.git.khres.dev/v1alpha1\nkind: Transformer\n", true},
		{"other version", "apiVersion: git.git.khres.dev/v1beta1\nkind: Transformer\n", false},
		{"other group", "apiVersion: oci.khres.dev/v1alpha1\nkind: Transformer\n", false},
		{"other kind", "apiVersion: git.git.khres.dev/v1alpha1\nkind: Generator\n", false},
		{"no type meta", "data: {}\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rl := &framework.ResourceList{Items: []*yaml.RNode{yaml.MustParse(tt.doc)}}
			require.NoError(t, NewKind(WithHosts(nil)).Process(context.Background(), rl))
			assert.Equal(t, tt.want, len(rl.Results) == 1)
		})
	}
}

func TestKind_Explicit(t *testing.T) {
	items := []*yaml.RNode{
		yaml.MustParse(`apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: with-url
spec:
  gitRepository:
    url: https://gitlab.com/org/registry.git/-/tree/main
`),
		// No URL: it defaults to the name.
		yaml.MustParse(`apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://example.invalid/org/repo.git
`),
		yaml.MustParse(`apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: broken
spec: [1, 2]
`),
		// A second Transformer for the same repository runs too, but the first keeps the setter.
		yaml.MustParse(`apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: same-repo
spec:
  gitRepository:
    url: https://gitlab.com/org/registry.git
`),
	}
	rl := &framework.ResourceList{Items: items}
	idx := krm.NewIndex(items)
	k := NewKind(WithHosts(nil))

	var engines []*GitEngine

	for _, item := range items {
		e, ok := k.Explicit(rl, item, idx)
		if !ok {
			continue
		}

		ge, isGit := e.(*GitEngine)
		require.True(t, isGit)

		engines = append(engines, ge)
	}

	require.Len(t, engines, 3, "the invalid Transformer is skipped")
	require.Len(t, rl.Results, 1, "the invalid Transformer gets an error result")
	assert.Equal(t, framework.Error, rl.Results[0].Severity)
	assert.Equal(t, "broken", rl.Results[0].ResourceRef.Name)
	assert.Equal(t, "with-url", engines[0].Config.Name)
	assert.Equal(t, "https://gitlab.com/org/registry.git",
		engines[0].Config.Spec.GitRepository.URL, "URL is normalized")
	assert.Equal(t, "https://example.invalid/org/repo.git", engines[1].Base.Name)
	assert.Equal(t, "same-repo", engines[2].Config.Name)

	for _, e := range engines {
		assert.Equal(t, []string{e.Config.Name}, e.Base.Setters,
			"an explicit Transformer writes the setters that name it, not its URL's")
	}
}

func TestKind_Discovered(t *testing.T) {
	const raw = "https://example.invalid/org/repo.git/charts/foo"

	e, key, err := NewKind(WithHosts(nil)).Discovered(raw, krm.NewIndex(nil))

	require.NoError(t, err)
	assert.Equal(t, raw, key, "registered under the setter URL, subpath included")

	ge, isGit := e.(*GitEngine)
	require.True(t, isGit)
	assert.Equal(t, raw, ge.Base.Name)
	assert.Nil(t, ge.Base.Selectors, "Process adds selectors per file")
	assert.Equal(t, "https://example.invalid/org/repo.git", ge.Config.Spec.GitRepository.URL)
	require.NotNil(t, ge.FilterRe)
	assert.True(t, ge.FilterRe.MatchString("charts/foo/v1.2.3"))
	assert.False(t, ge.FilterRe.MatchString("v1.2.3"))
}

func TestNewVirtualEngine(t *testing.T) {
	const base = "https://example.invalid/org/repo.git"

	idx := krm.NewIndex(nil)

	t.Run("plain url keeps the default SemVer filter", func(t *testing.T) {
		e := newVirtualEngine(base, base, idx)

		assert.Equal(t, base, e.Base.Name)
		assert.Nil(t, e.Base.Selectors, "Process adds selectors per file")
		require.NotNil(t, e.FilterRe)
		assert.True(t, e.FilterRe.MatchString("v1.2.3"))
		assert.False(t, e.FilterRe.MatchString("charts/foo/v1.2.3"))
		assert.Equal(t, base, e.Config.Spec.GitRepository.URL)
	})

	t.Run("subpath anchors the filter to the subpath", func(t *testing.T) {
		raw := base + "/charts/foo"
		e := newVirtualEngine(raw, base, idx)

		assert.Equal(t, raw, e.Base.Name)
		assert.Equal(t, base, e.Config.Spec.GitRepository.URL)
		require.NotNil(t, e.FilterRe)
		assert.True(t, e.FilterRe.MatchString("charts/foo/v1.2.3"))
		assert.True(t, e.FilterRe.MatchString("charts/foo/1.2.3-rc.1+build.5"))
		assert.False(t, e.FilterRe.MatchString("v1.2.3"))
		assert.False(t, e.FilterRe.MatchString("charts/foobar/v1.2.3"))
	})

	t.Run("empty subpath keeps the default filter", func(t *testing.T) {
		e := newVirtualEngine(base+"/", base, idx)
		require.NotNil(t, e.FilterRe)
		assert.True(t, e.FilterRe.MatchString("v1.2.3"))
	})
}

func TestSubpathRegex_QuotesMetacharacters(t *testing.T) {
	re := regexp.MustCompile(version.PrefixedSemVerExpr("a.b+c/"))

	assert.True(t, re.MatchString("a.b+c/v1.0.0"))
	assert.False(t, re.MatchString("aXbbc/v1.0.0"), "dot and plus are literal")
}

func TestGitSignature_Discovery(t *testing.T) {
	d := ktransform.NewDiscovery([]string{githubHost}, regexp.MustCompile(gitSignaturePattern))
	node := yaml.MustParse(`a: 1 # kpt-set: ${https://github.com/org/repo.git}
b: 2 # kpt-set: ${https://github.com/org/repo.git?ref/hash/short}
c: 3 # kpt-set: ${ssh://github.com/org/other.git}
d: 4 # kpt-set: ${https://github.com/org/no-suffix}
e: 5 # kpt-set: ${oci://github.com/org/repo.git}
f: 6 # kpt-set: ${https://gitlab.com/org/repo.git}
`)

	assert.Equal(t, []string{
		"https://github.com/org/repo.git",
		"https://github.com/org/repo.git",
		"ssh://github.com/org/other.git",
	}, d.ScanAST(node.YNode()))
}

// TestGitSignature_DiscoversSubpath checks that a setter for a monorepo subpath is discovered
// with its subpath, which newVirtualEngine needs to anchor the tag filter, and without a
// metadata suffix.
func TestGitSignature_DiscoversSubpath(t *testing.T) {
	d := ktransform.NewDiscovery([]string{githubHost}, regexp.MustCompile(gitSignaturePattern))
	node := yaml.MustParse("a: 1 # kpt-set: ${https://github.com/org/repo.git/charts/foo}\n" +
		"b: 2 # kpt-set: ${https://github.com/org/repo.git/charts/foo?ref/hash/short}\n")

	assert.Equal(t, []string{
		"https://github.com/org/repo.git/charts/foo",
		"https://github.com/org/repo.git/charts/foo",
	}, d.ScanAST(node.YNode()))
}
