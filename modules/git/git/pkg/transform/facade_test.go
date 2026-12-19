// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/git/git/internal/gittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

func TestExists(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v1.0.0", r.Commit("one"))

	assert.True(t, transform.Exists(context.Background(), r.URL()))
	assert.False(t, transform.Exists(context.Background(),
		"file://"+filepath.Join(t.TempDir(), "absent")))
}

func TestResolveVersion(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	c2 := r.Commit("two")
	r.AnnotatedTag("v1.0.0", c1)
	r.AnnotatedTag("v1.5.0", c2)
	r.LightweightTag("v2.0.0-rc.1", c2)
	r.LightweightTag("latest", c2)

	tests := []struct {
		name        string
		constraints string
		resolved    string
		latest      string
	}{
		{name: "any stable version", constraints: "*", resolved: "1.5.0", latest: versionRC},
		{name: "constrained", constraints: "<1.5", resolved: "1.0.0", latest: versionRC},
		{name: "pre-release allowed", constraints: ">=2.0.0-0", resolved: versionRC},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gt := v1alpha1.NewVirtualTransformer(r.URL())
			gt.Spec.Policy.SemVer.Constraints = tt.constraints

			resolved, latest, err := transform.ResolveVersion(context.Background(), gt)
			require.NoError(t, err)

			assert.Equal(t, tt.resolved, resolved)

			want := tt.latest
			if want == "" {
				want = tt.resolved
			}

			assert.Equal(t, want, latest)
		})
	}
}

func TestResolveVersion_NoMatchFails(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v1.0.0", r.Commit("one"))

	gt := v1alpha1.NewVirtualTransformer(r.URL())
	gt.Spec.Policy = &version.Policy{SemVer: &version.SemVer{Constraints: ">=2"}}

	_, _, err := transform.ResolveVersion(context.Background(), gt)
	require.Error(t, err, "a policy that matches no tag fails, not resolves to nothing")
}

func TestResolveVersion_Errors(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v1.0.0", r.Commit("one"))

	t.Run("unreachable remote", func(t *testing.T) {
		// Bound the default lister's retries with the context.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		missing := "file://" + filepath.Join(t.TempDir(), "absent")

		_, _, err := transform.ResolveVersion(ctx, v1alpha1.NewVirtualTransformer(missing))
		require.ErrorContains(t, err, "git fetch failed for "+missing)
	})

	t.Run("pin not found", func(t *testing.T) {
		gt := &v1alpha1.Transformer{}
		gt.Name = r.URL()
		gt.Spec.GitRepository = &v1alpha1.GitRepository{
			Ref: &v1alpha1.GitRef{Type: "tag", Name: "v9.9.9"},
		}

		_, _, err := transform.ResolveVersion(context.Background(), gt)
		require.ErrorContains(t, err, `explicit pin "v9.9.9" not found`)
	})
}

func TestCeiling(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v1.5.0", r.Commit("one"))

	ctx := context.Background()

	// By URL, probed and resolved through a virtual Transformer.
	for _, idx := range []*krm.Index{nil, krm.NewIndex(nil)} {
		c, err := transform.Ceiling(ctx, idx, r.URL())
		require.NoError(t, err)
		assert.Equal(t, "1.5.0", c.String())
	}

	// By the name of a Git Transformer in the index.
	named := yaml.MustParse("apiVersion: " + v1alpha1.Group + "/" + v1alpha1.Version +
		"\nkind: Transformer\nmetadata:\n  name: pinned-repo\nspec:\n  gitRepository:\n    url: " +
		r.URL() + "\n")
	idx := krm.NewIndex([]*yaml.RNode{named})
	c, err := transform.Ceiling(ctx, idx, "pinned-repo")
	require.NoError(t, err)
	assert.Equal(t, "1.5.0", c.String())

	// No ref sets no ceiling.
	c, err = transform.Ceiling(ctx, idx, "")
	require.ErrorIs(t, err, transform.ErrNoGitRef)
	assert.Nil(t, c)

	// A missing repository and an undecodable Transformer fail.
	_, err = transform.Ceiling(ctx, idx, "file://"+filepath.Join(t.TempDir(), "absent"))
	require.Error(t, err)

	bad := yaml.MustParse("apiVersion: " + v1alpha1.Group + "/" + v1alpha1.Version +
		"\nkind: Transformer\nmetadata:\n  name: bad\nspec: [1, 2]\n")
	_, err = transform.Ceiling(ctx, krm.NewIndex([]*yaml.RNode{bad}), "bad")
	require.Error(t, err)

	// A field a Transformer does not have fails, naming it, rather than being left out.
	misspelled := yaml.MustParse("apiVersion: " + v1alpha1.Group + "/" + v1alpha1.Version +
		"\nkind: Transformer\nmetadata:\n  name: misspelled\nspec:\n  gitRepository:\n" +
		"    url: " + r.URL() + "\n    ulr: " + r.URL() + "\n")
	_, err = transform.Ceiling(ctx, krm.NewIndex([]*yaml.RNode{misspelled}), "misspelled")
	require.ErrorContains(t, err, `unknown field "ulr"`)
}

// Cap keeps the candidates no newer than the gitRef's version, and every candidate
// without a gitRef.
func TestCap(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v1.5.0", r.Commit("one"))

	ctx := context.Background()
	name := func(s string) string { return s }
	candidates := []string{"1.4.0", "v1.5.0", "2.0.0", "latest"}

	got, err := transform.Cap(nil, r.URL(), name)(ctx, candidates)
	require.NoError(t, err)
	assert.Equal(t, []string{"1.4.0", "v1.5.0", "latest"}, got)

	got, err = transform.Cap(nil, "", name)(ctx, candidates)
	require.NoError(t, err)
	assert.Equal(t, candidates, got)

	_, err = transform.Cap(nil, "file://"+filepath.Join(t.TempDir(), "absent"), name)(
		ctx, candidates)
	require.Error(t, err)
}

// FileAt reads a file at the commit of the tag the repository resolves to, its
// highest, annotated or not, and fails for a path that commit lacks.
func TestFileAt(t *testing.T) {
	r := gittest.New(t)
	r.AnnotatedTag("v1.0.0", r.Commit("one"))
	r.LightweightTag("v2.0.0", r.Commit("two"))
	r.Commit("unreleased")

	got, err := transform.FileAt(t.Context(), nil, r.URL(), "file.txt")
	require.NoError(t, err)
	assert.Equal(t, "two", string(got))

	_, err = transform.FileAt(t.Context(), nil, r.URL(), "missing.json")
	assert.ErrorContains(t, err, "missing.json at v2.0.0")
}
