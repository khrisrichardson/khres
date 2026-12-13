// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/toolchains/git/git/internal/gittest"

	"github.com/khrisrichardson/khres/toolchains/git/git/internal/providertest"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

const testRepoURL = "https://example.invalid/org/repo.git"

func hashOf(c string) string { return strings.Repeat(c, 40) }

// engineWithRefs builds an engine for gt whose lister returns refs.
func engineWithRefs(
	t *testing.T, gt *v1alpha1.Transformer, refs ...*plumbing.Reference,
) *transform.GitEngine {
	t.Helper()

	m := new(providertest.MockLister)
	m.On("List", mock.Anything, mock.AnythingOfType("*v1alpha1.GitRepository")).
		Return(refs, nil).Once()

	e := transform.NewGitEngine(gt, krm.NewIndex(nil))
	e.Lister = m

	return e
}

func candidateNames(e *transform.GitEngine) []string {
	names := make([]string, 0, len(e.Base.Status.Candidates))
	for _, c := range e.Base.Status.Candidates {
		names = append(names, c.Ref.Name().Short())
	}

	return names
}

func pinnedTransformer(name string) *v1alpha1.Transformer {
	gt := &v1alpha1.Transformer{}
	gt.Name = "pinned"
	gt.Spec.GitRepository = &v1alpha1.GitRepository{
		URL: testRepoURL,
		Ref: &v1alpha1.GitRef{Type: refTag, Name: name},
	}

	return gt
}

func TestNewGitEngine_Defaults(t *testing.T) {
	gt := &v1alpha1.Transformer{}
	gt.Name = testRepoURL

	e := transform.NewGitEngine(gt, krm.NewIndex(nil))

	assert.Same(t, gt, e.Config)
	assert.Equal(t, testRepoURL, e.Base.Name, "URL defaults to the transformer name")
	assert.Equal(t, []krm.TargetSelector{{}}, e.Base.Selectors, "catch-all target")
	require.NotNil(t, e.FilterRe, "default SemVer filter is compiled")
	assert.True(t, e.FilterRe.MatchString("v1.2.3"))
	assert.False(t, e.FilterRe.MatchString("main"))
	assert.NotNil(t, e.Base.SelectionPolicy)
	assert.Equal(t, "v9.9.9",
		e.Base.NameFn(&provider.GitMetadata{Ref: providertest.NewRef("refs/tags/v9.9.9", hashOf("a"))}))
	require.NoError(t, e.Default())
}

func TestNewGitEngine_CopiesTargets(t *testing.T) {
	gt := v1alpha1.NewVirtualTransformer(testRepoURL)
	gt.Spec.Targets = []krm.TargetSelector{
		{Path: "a.yaml", Name: "x", Namespace: "ns", LabelSelector: "app=x"},
		{Gvk: krm.GVK{Version: "v1", Kind: "ConfigMap"}, AnnotationSelector: "k=v"},
	}
	gt.Spec.Paths = []string{pathVersion}

	e := transform.NewGitEngine(gt, krm.NewIndex(nil))

	assert.Equal(t, gt.Spec.Targets, e.Base.Selectors)
	assert.Equal(t, []string{pathVersion}, e.Base.Paths)
}

// A Transformer that tracks a branch lets its pin's commit change, since the head
// moving is the update; one that tracks a tag does so only when it says its tags
// move on purpose.
func TestNewGitEngine_BranchMoves(t *testing.T) {
	for _, c := range []struct {
		ref     string
		mutable bool
		want    bool
	}{
		{refBranch, false, true},
		{refTag, false, false},
		{"commit", false, false},
		{refTag, true, true},
	} {
		gt := v1alpha1.NewVirtualTransformer(testRepoURL)
		gt.Spec.GitRepository = &v1alpha1.GitRepository{Ref: &v1alpha1.GitRef{Type: c.ref, Name: "main"}}
		gt.Spec.MutableTags = c.mutable

		e := transform.NewGitEngine(gt, krm.NewIndex(nil))

		assert.Equal(t, c.want, e.Base.MutableTags, "ref type %s, mutableTags %v", c.ref, c.mutable)
	}
}

// An invalid filter fails the run: without it the engine would track every tag.
func TestNewGitEngine_InvalidFilterRegexFails(t *testing.T) {
	gt := v1alpha1.NewVirtualTransformer(testRepoURL)
	gt.Spec.Filter = &version.Filter{RegExp: &version.RegExp{Expr: "("}}

	e := engineWithRefs(t, gt,
		providertest.NewRef("refs/tags/v1.0.0", hashOf("1")),
		providertest.NewRef("refs/tags/nightly", hashOf("2")),
	)
	assert.Nil(t, e.FilterRe)

	err := e.CollectData(context.Background())
	require.ErrorContains(t, err, "invalid filter regexp")
	assert.Empty(t, candidateNames(e), "nothing is listed")
}

func TestGitEngine_CollectData_FiltersCandidates(t *testing.T) {
	tests := []struct {
		name   string
		filter *version.Filter
		want   []string
	}{
		{
			name: "default semver filter",
			want: []string{"v2.0.0", "1.0.0"},
		},
		{
			name:   "custom regexp",
			filter: &version.Filter{RegExp: &version.RegExp{Expr: `^release-`}},
			want:   []string{"release-1"},
		},
		{
			name:   "equals",
			filter: &version.Filter{Equals: &version.Equals{Value: tagNightly}},
			want:   []string{tagNightly},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gt := v1alpha1.NewVirtualTransformer(testRepoURL)
			if tt.filter != nil {
				gt.Spec.Filter = tt.filter
				// Ordered by name, since no SemVer policy orders these tags.
				gt.Spec.Policy = &version.Policy{Alphabetical: &version.Alphabetical{}}
			}

			e := engineWithRefs(t, gt,
				providertest.NewRef("refs/tags/v2.0.0", hashOf("1")),
				providertest.NewRef("refs/tags/1.0.0", hashOf("2")),
				providertest.NewRef("refs/tags/nightly", hashOf("3")),
				providertest.NewRef("refs/tags/release-1", hashOf("4")),
			)

			require.NoError(t, e.CollectData(context.Background()))
			assert.Equal(t, tt.want, candidateNames(e))
		})
	}
}

// A tag pin's engine tells whether a tag still names a commit, so a pin that
// holds only the commit can catch a tag moved off it. Only tags that end in a
// full version count, the filter's too, so a floating v2 left on the commit
// v2.0.0 moved off does not hide the move; a repository with no such tags
// counts every tag. A commit can be abbreviated, and a placeholder is no commit
// to check. A branch names no commit by a tag.
func TestGitEngine_CollectData_Tagged(t *testing.T) {
	e := engineWithRefs(t, v1alpha1.NewVirtualTransformer(testRepoURL),
		providertest.NewRef("refs/tags/v2.0.0", hashOf("a")),
		providertest.NewRef("refs/tags/helm-chart-1.0.0", hashOf("b")),
		providertest.NewRef("refs/tags/v2", hashOf("c")),
	)
	require.NoError(t, e.CollectData(context.Background()))
	require.NotNil(t, e.Base.Tagged)

	for commit, want := range map[string]bool{
		hashOf("a"):     true,
		hashOf("b"):     true,
		hashOf("a")[:7]: true,
		hashOf("c"):     false,
		hashOf("d"):     false,
		"unset":         true,
		hashOf("0"):     true,
		"0000000":       true,
		"":              true,
	} {
		assert.Equal(t, want, e.Base.Tagged(commit), commit)
	}

	gt := v1alpha1.NewVirtualTransformer(testRepoURL)
	gt.Spec.Policy = &version.Policy{Alphabetical: &version.Alphabetical{}}
	gt.Spec.Filter = &version.Filter{RegExp: &version.RegExp{Expr: `^20`}}
	e = engineWithRefs(t, gt,
		providertest.NewRef("refs/tags/2026_06_11.a9c61ff", hashOf("a")),
		providertest.NewRef("refs/tags/nightly", hashOf("b")),
	)
	require.NoError(t, e.CollectData(context.Background()))
	assert.True(t, e.Base.Tagged(hashOf("b")), "with no full versions, every tag counts")

	gt = pinnedTransformer("main")
	gt.Spec.GitRepository.Ref.Type = refBranch
	e = engineWithRefs(t, gt, providertest.NewRef("refs/heads/main", hashOf("a")))
	require.NoError(t, e.CollectData(context.Background()))
	assert.Nil(t, e.Base.Tagged)
}

func TestGitEngine_CollectData_Pin(t *testing.T) {
	refs := []*plumbing.Reference{
		providertest.NewRef("refs/tags/v2.0.0", hashOf("a")),
		providertest.NewRef("refs/tags/v1.0.0", hashOf("b")),
	}

	tests := []struct {
		name    string
		pin     string
		want    string
		wantErr string
	}{
		{name: "by name", pin: tagV100, want: tagV100},
		{name: "by commit hash", pin: hashOf("a"), want: "v2.0.0"},
		{name: "missing", pin: "v3.0.0", wantErr: `explicit pin "v3.0.0" not found`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := engineWithRefs(t, pinnedTransformer(tt.pin), refs...)
			assert.Nil(t, e.FilterRe, "a pinned transformer gets no default filter")

			err := e.CollectData(context.Background())
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.ErrorContains(t, err, testRepoURL)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, []string{tt.want}, candidateNames(e))
		})
	}
}

func TestGitEngine_CollectData_UsesRemoteListerByDefault(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	r.AnnotatedTag(tagV100, c1)

	gt := v1alpha1.NewVirtualTransformer(r.URL())
	e := transform.NewGitEngine(gt, krm.NewIndex(nil))
	require.Nil(t, e.Lister)

	require.NoError(t, e.CollectData(context.Background()))

	assert.IsType(t, &provider.RemoteLister{}, e.Lister)
	require.Len(t, e.Base.Status.Candidates, 1)
	assert.Equal(t, c1, e.Base.Status.Candidates[0].Ref.Hash(), "annotated tag peeled to commit")
}

func TestGitEngine_CollectData_ListerError(t *testing.T) {
	gittest.Hermetic(t)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	gt := v1alpha1.NewVirtualTransformer("file://" + t.TempDir() + "/absent")
	e := transform.NewGitEngine(gt, krm.NewIndex(nil))

	err := e.CollectData(ctx)
	require.ErrorContains(t, err, "git fetch failed for file://")
	assert.Empty(t, e.Base.Status.Candidates)
}

func TestGitEngine_Versions(t *testing.T) {
	t.Run("nothing resolved", func(t *testing.T) {
		e := transform.NewGitEngine(v1alpha1.NewVirtualTransformer(testRepoURL), krm.NewIndex(nil))
		resolved, latest := e.Versions()
		assert.Empty(t, resolved)
		assert.Empty(t, latest)
	})

	t.Run("semver resolved and latest", func(t *testing.T) {
		gt := v1alpha1.NewVirtualTransformer(testRepoURL)
		gt.Spec.Policy.SemVer.Constraints = "<2.0.0"
		e := engineWithRefs(t, gt,
			providertest.NewRef("refs/tags/v2.1.0", hashOf("1")),
			providertest.NewRef("refs/tags/v1.4.0", hashOf("2")),
			providertest.NewRef("refs/tags/v1.3.0", hashOf("3")),
		)
		require.NoError(t, e.CollectData(context.Background()))
		require.NoError(t, e.Base.Resolve(e.FilterRe))

		// semverString reports the parsed version, without the "v" the policy strips.
		resolved, latest := e.Versions()
		assert.Equal(t, "1.4.0", resolved)
		assert.Equal(t, "2.1.0", latest)
	})

	t.Run("non-semver winner reports its raw name", func(t *testing.T) {
		gt := &v1alpha1.Transformer{}
		gt.Name = testRepoURL
		gt.Spec.GitRepository = &v1alpha1.GitRepository{Ref: &v1alpha1.GitRef{Type: refBranch}}
		gt.Spec.Filter = &version.Filter{RegExp: &version.RegExp{Expr: `^release/`}}
		gt.Spec.Policy = &version.Policy{Alphabetical: &version.Alphabetical{}}
		e := engineWithRefs(t, gt,
			providertest.NewRef("refs/heads/release/a", hashOf("1")),
			providertest.NewRef("refs/heads/release/c", hashOf("2")),
			providertest.NewRef("refs/heads/main", hashOf("3")),
		)
		require.NoError(t, e.CollectData(context.Background()))
		require.NoError(t, e.Base.Resolve(e.FilterRe))

		resolved, _ := e.Versions()
		assert.Equal(t, "release/c", resolved)
	})
}

// TestGitEngine_LocalRepo_SettersUseCommitOfAnnotatedTag runs CollectData and Process against
// a real repository and checks the ?ref/hash setters receive the tagged commit.
func TestGitEngine_LocalRepo_SettersUseCommitOfAnnotatedTag(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	c2 := r.Commit("two")
	r.LightweightTag(tagV100, c1)
	tagObject := r.AnnotatedTag("v1.1.0", c2)
	require.NotEqual(t, c2, tagObject)

	node := yaml.MustParse(`apiVersion: v1
kind: ConfigMap
metadata:
  name: app
data:
  version: v0.0.0 # kpt-set: ${` + r.URL() + `}
  sha: old # kpt-set: ${` + r.URL() + `?ref/hash/string}
  short: old # kpt-set: ${` + r.URL() + `?ref/hash/short}
  minor: "0" # kpt-set: ${` + r.URL() + `?semver/minor}
`)
	items := []*yaml.RNode{node}
	e := transform.NewGitEngine(v1alpha1.NewVirtualTransformer(r.URL()), krm.NewIndex(items))

	require.NoError(t, e.CollectData(context.Background()))
	require.NoError(t, e.Base.Process(items, e.FilterRe))

	data := node.GetDataMap()
	assert.Equal(t, "v1.1.0", data["version"])
	assert.Equal(t, c2.String(), data["sha"], "commit, not the tag object %s", tagObject)
	assert.Equal(t, c2.String()[:7], data["short"])
	assert.Equal(t, "1", data["minor"])

	results := e.Base.Results()
	require.Len(t, results, 1)
	assert.Equal(t, "["+r.URL()+"] updated to v1.1.0", results[0].Message)
}

// TestGitEngine_PinnedBranchIsApplied pins a transformer to a branch of a real repository,
// whose name no policy could order.
func TestGitEngine_PinnedBranchIsApplied(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")

	gt := &v1alpha1.Transformer{}
	gt.Name = "pinned"
	gt.Spec.GitRepository = &v1alpha1.GitRepository{
		URL: r.URL(),
		Ref: &v1alpha1.GitRef{Type: refBranch, Name: "master"},
	}
	gt.Spec.Paths = []string{pathVersion}

	node := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: app\n" +
		"data:\n  version: unset\n")
	items := []*yaml.RNode{node}
	e := transform.NewGitEngine(gt, krm.NewIndex(items))

	require.NoError(t, e.CollectData(context.Background()))
	require.Len(t, e.Base.Status.Candidates, 1)
	assert.Equal(t, c1, e.Base.Status.Candidates[0].Ref.Hash())

	require.NoError(t, e.Base.Process(items, e.FilterRe))
	assert.Equal(t, "master", node.GetDataMap()["version"])
}

// A repository whose tags all carry a prefix resolves through the versions in the tag names:
// the setter takes the bare version, and ?ref/name/short the tag itself.
func TestGitEngine_PrefixedTagsResolve(t *testing.T) {
	const url = "https://example.invalid/org/charts.git"

	refs := []*plumbing.Reference{
		providertest.NewRef("refs/tags/helm-chart-4.11.0", hashOf("1")),
		providertest.NewRef("refs/tags/helm-chart-4.12.0", hashOf("2")),
		providertest.NewRef("refs/tags/helm-chart-4.13.0-beta.1", hashOf("3")),
	}
	node := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: app\ndata:\n" +
		"  version: old # kpt-set: ${" + url + "}\n" +
		"  minor: old # kpt-set: ${" + url + "?semver/minor}\n" +
		"  tag: old # kpt-set: ${" + url + "?ref/name/short}\n")
	items := []*yaml.RNode{node}

	e := engineWithRefs(t, v1alpha1.NewVirtualTransformer(url), refs...)
	e.Base.Index = krm.NewIndex(items)
	require.NoError(t, e.CollectData(context.Background()))
	require.NoError(t, e.Base.Process(items, e.FilterRe))

	data := node.GetDataMap()
	assert.Equal(t, "4.12.0", data["version"])
	assert.Equal(t, "12", data["minor"])
	assert.Equal(t, "helm-chart-4.12.0", data["tag"])

	resolved, latest := e.Versions()
	assert.Equal(t, "4.12.0", resolved, "a Git ceiling reads the bare version")
	assert.Equal(t, "4.13.0-beta.1", latest)
}

// An explicit filter says which tags count, so the tag-name fallback never looks past it.
func TestGitEngine_ExplicitFilterHasNoTagNameFallback(t *testing.T) {
	gt := v1alpha1.NewVirtualTransformer(testRepoURL)
	gt.Spec.Filter = &version.Filter{RegExp: &version.RegExp{Expr: `^v\d+\.\d+\.\d+$`}}
	e := engineWithRefs(t, gt, providertest.NewRef("refs/tags/helm-chart-4.12.0", hashOf("1")))

	require.ErrorContains(t, e.CollectData(context.Background()), "no candidate versions")
	assert.Nil(t, e.Base.Status.Resolved)
	assert.Empty(t, e.Base.Status.Candidates)
}

// A repository whose references select no version fails, though no file names it, as a
// list engine's source does, rather than leaving its pins looking current.
func TestGitEngine_CollectData_FailsWithNothingSelectable(t *testing.T) {
	gt := v1alpha1.NewVirtualTransformer(testRepoURL)
	e := engineWithRefs(t, gt, providertest.NewRef("refs/tags/nightly", hashOf("1")))

	require.ErrorContains(t, e.CollectData(context.Background()), testRepoURL)
}

// Tags that match the default filter never reach the fallback, even beside prefixed ones.
func TestGitEngine_SemVerTagsWinOverTagNames(t *testing.T) {
	e := engineWithRefs(t, v1alpha1.NewVirtualTransformer(testRepoURL),
		providertest.NewRef("refs/tags/v1.0.0", hashOf("1")),
		providertest.NewRef("refs/tags/helm-chart-9.0.0", hashOf("2")),
	)
	require.NoError(t, e.CollectData(context.Background()))
	require.NoError(t, e.Base.Resolve(e.FilterRe))
	resolved, _ := e.Versions()
	assert.Equal(t, "1.0.0", resolved)
}
