// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Masterminds/semver/v3"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/provider"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

func metas(tags ...string) []*provider.OciMetadata {
	out := make([]*provider.OciMetadata, 0, len(tags))
	for _, tag := range tags {
		out = append(out, &provider.OciMetadata{Tag: tag})
	}

	return out
}

func tagsOf(ms []*provider.OciMetadata) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Tag)
	}

	return out
}

// The ceiling is absolute: a tag above it is dropped whatever its major version.
// Tags that are not SemVer are left to the filter and policy.
func TestCeilingIsAbsolute(t *testing.T) {
	got := ktransform.BelowCeiling(
		metas(ociTag3220, ociTag3225, ociTag3238, "4.0.0", "2.9.9", "latest", "v3.22.1"),
		semver.MustParse(ociTag3225), func(m *provider.OciMetadata) string { return m.Tag },
	)

	want := []string{ociTag3220, ociTag3225, "2.9.9", "latest", "v3.22.1"}
	if !slices.Equal(tagsOf(got), want) {
		t.Errorf("capped = %v, want %v", tagsOf(got), want)
	}
}

// ceilingEngine returns an engine over the OCI tags 3.22.0, 3.22.5 and 3.23.8
// whose GitRef is gitRef, with items indexed.
func ceilingEngine(
	gitRef string, items ...*yaml.RNode,
) *ktransform.ListEngine[*provider.OciMetadata] {
	lister := &fakeLister{
		tags:   []string{ociTag3220, ociTag3225, ociTag3238},
		digest: digestABC,
	}

	return transform.New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		OciRepository: &v1alpha1.OciRepository{Name: imageAlpine},
		GitRef:        gitRef,
	}}, krm.NewIndex(items), lister)
}

func resolvedTag(t *testing.T, e *ktransform.ListEngine[*provider.OciMetadata]) string {
	t.Helper()

	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	if e.Base.Status.Resolved == nil {
		t.Fatal("nothing resolved")
	}

	return e.Base.Status.Resolved.Data.Tag
}

func gitTransformer(t *testing.T, name, spec string) *yaml.RNode {
	t.Helper()

	node, err := yaml.Parse(`apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: ` + name + `
spec:
` + spec)
	if err != nil {
		t.Fatalf("parse git transformer: %v", err)
	}

	return node
}

// A GitRef URL with no matching Transformer in the index uses a virtual one:
// the newest git tag caps the image tags, whatever their major version.
func TestCollectDataAppliesGitCeiling(t *testing.T) {
	url := serveGitRepo(t, "alpine", "v3.21.0", "v3.22.5")
	e := ceilingEngine(url)

	if got := resolvedTag(t, e); got != ociTag3225 {
		t.Errorf("resolved = %s, want %s capped by the git tag v3.22.5", got, ociTag3225)
	}

	if !slices.Equal(tagsOf(e.Base.Status.Candidates), []string{ociTag3220, ociTag3225}) {
		t.Errorf("candidates = %v", tagsOf(e.Base.Status.Candidates))
	}
}

// A git Transformer in the index under the GitRef name supplies the filter and
// policy for the ceiling.
func TestCollectDataUsesIndexedGitTransformer(t *testing.T) {
	url := serveGitRepo(t, "alpine-indexed", "v3.22.0", "v3.22.5")
	gt := gitTransformer(t, url, `  gitRepository:
    url: `+url+`
  filter:
    regexp:
      expr: ^v3\.22\.0$
`)
	e := ceilingEngine(url, gt)

	if got := resolvedTag(t, e); got != ociTag3220 {
		t.Errorf("resolved = %s, want %s from the indexed filter", got, ociTag3220)
	}
}

func TestCollectDataFailsOnUnreachableGitRef(t *testing.T) {
	serveGitRepo(t, "unused")

	e := ceilingEngine(memGitScheme + "://repos/missing.git")

	if err := e.CollectData(context.Background()); err == nil {
		t.Error("CollectData succeeded with a gitRef it cannot resolve, want a failure: " +
			"dropping the cap would let the image move past it")
	}
}

// A git Transformer in the index that cannot be decoded fails the run.
func TestCollectDataFailsOnMalformedGitTransformer(t *testing.T) {
	url := serveGitRepo(t, "alpine-malformed", "v3.22.5")
	gt := gitTransformer(t, url, "  gitRepository: not-a-map\n")
	e := ceilingEngine(url, gt)

	if err := e.CollectData(context.Background()); err == nil {
		t.Error("CollectData succeeded with a gitRef it cannot resolve, want a failure: " +
			"dropping the cap would let the image move past it")
	}
}

// A git resolution error, here a pinned ref the repository lacks, fails the run.
func TestCollectDataFailsOnGitResolutionError(t *testing.T) {
	url := serveGitRepo(t, "alpine-pinned", "v3.22.5")
	gt := gitTransformer(t, url, `  gitRepository:
    url: `+url+`
    ref:
      name: v9.9.9
`)
	e := ceilingEngine(url, gt)

	if err := e.CollectData(context.Background()); err == nil {
		t.Error("CollectData succeeded with a gitRef it cannot resolve, want a failure: " +
			"dropping the cap would let the image move past it")
	}
}

// A gitRef whose repository has no SemVer tag fails rather than leaving the image
// uncapped.
func TestCollectDataFailsWithoutGitVersion(t *testing.T) {
	url := serveGitRepo(t, "alpine-untagged", "nightly")
	if err := ceilingEngine(url).CollectData(context.Background()); err == nil {
		t.Error("CollectData succeeded under a gitRef with no SemVer tag, want a failure")
	}
}

// GitRef is documented as "the name of a git Transformer". A Transformer named
// alpine-git in the index, pointing at a reachable repository, should cap the image.
func TestCollectDataGitRefByTransformerName(t *testing.T) {
	url := serveGitRepo(t, "alpine-named", "v3.22.5")
	gt := gitTransformer(t, "alpine-git", "  gitRepository:\n    url: "+url+"\n")
	e := ceilingEngine("alpine-git", gt)

	if got := resolvedTag(t, e); got != ociTag3225 {
		t.Errorf("resolved = %s, want %s capped by alpine-git", got, ociTag3225)
	}
}
