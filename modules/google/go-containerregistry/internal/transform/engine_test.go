// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/provider"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// noneSelectable is the error of an engine that resolves no tag.
const noneSelectable = "no version of"

// fakeLister returns fixed tags, named after the repository listed, and a digest
// or an error for every tag.
type fakeLister struct {
	tags      []string
	listErr   error
	digest    string
	digestErr error

	// mu guards the records below, since engines that share the lister call it
	// at once; a test reads them once the run has returned.
	mu sync.Mutex
	// listed counts the List calls.
	listed int
	// digestTags records the tag of every Digest call.
	digestTags []string
	// annotations are what Annotations returns for every digest, and
	// annotated records the digest of every Annotations call.
	annotations map[string]string
	annotated   []string
}

func (f *fakeLister) Annotations(
	_ context.Context, _ *v1alpha1.OciRepository, digest string,
) (map[string]string, error) {
	f.mu.Lock()
	f.annotated = append(f.annotated, digest)
	f.mu.Unlock()

	return f.annotations, nil
}

func (f *fakeLister) List(
	_ context.Context, cfg *v1alpha1.OciRepository,
) ([]*provider.OciMetadata, error) {
	f.mu.Lock()
	f.listed++
	f.mu.Unlock()

	if f.listErr != nil {
		return nil, f.listErr
	}

	out := make([]*provider.OciMetadata, 0, len(f.tags))
	for _, tag := range f.tags {
		out = append(out, &provider.OciMetadata{Tag: tag, Name: cfg.Name})
	}

	return out, nil
}

func (f *fakeLister) Digest(
	_ context.Context, _ *v1alpha1.OciRepository, tag string,
) (string, error) {
	f.mu.Lock()
	f.digestTags = append(f.digestTags, tag)
	f.mu.Unlock()

	return f.digest, f.digestErr
}

// newEngine returns an engine for imageAlpine whose tags and digests come from lister.
func newEngine(lister provider.Lister) *ktransform.ListEngine[*provider.OciMetadata] {
	return transform.New(&v1alpha1.Transformer{
		Spec: v1alpha1.TransformerSpec{
			OciRepository: &v1alpha1.OciRepository{Name: imageAlpine},
		},
	}, krm.NewIndex(nil), lister)
}

func TestCollectDataPinsWinnerDigest(t *testing.T) {
	e := newEngine(&fakeLister{tags: []string{ociTag3220, ociTag3238}, digest: digestABC})

	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	resolved := e.Base.Status.Resolved
	if resolved == nil {
		t.Fatal("no winner")
	}

	if got := e.Base.ValueFn(resolved.Data); got != ociTag3238+"@"+digestABC {
		t.Errorf("value = %q, want %s@%s", got, ociTag3238, digestABC)
	}
}

// A failed digest lookup must not turn a tag@digest pin into a bare tag, nor leave
// it stale while it looks current: it fails the engine.
func TestCollectDataFailsWhenDigestFails(t *testing.T) {
	e := newEngine(&fakeLister{
		tags:      []string{ociTag3220, ociTag3238},
		digestErr: errors.New("429 Too Many Requests"),
	})

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), "429 Too Many Requests") {
		t.Fatalf("CollectData = %v, want the digest error", err)
	}

	if len(e.Base.Results()) != 0 {
		t.Errorf("results = %v, want none", e.Base.Results())
	}
}

// An empty digest, which a registry can return without an error, is a failed lookup too.
func TestCollectDataFailsWhenDigestEmpty(t *testing.T) {
	e := newEngine(&fakeLister{tags: []string{ociTag3220, ociTag3238}})

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no digest returned") {
		t.Fatalf("CollectData = %v, want an empty-digest error", err)
	}
}

// An image with only pre-release tags resolves to the highest one under "*".
func TestCollectDataFallsBackToPreRelease(t *testing.T) {
	e := newEngine(&fakeLister{
		tags:   []string{"0.1.0-alpha.9", "0.1.0-alpha.33"},
		digest: digestABC,
	})

	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	resolved := e.Base.Status.Resolved
	if resolved == nil || resolved.Value != "0.1.0-alpha.33" {
		t.Fatalf("resolved = %v, want 0.1.0-alpha.33", resolved)
	}
}

// A failed listing fails the engine, since skipping it would leave the pin stale,
// and no digest is fetched.
func TestCollectDataFailsWhenListFails(t *testing.T) {
	lister := &fakeLister{listErr: errors.New("UNAUTHORIZED")}
	e := newEngine(lister)

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), "UNAUTHORIZED") {
		t.Fatalf("CollectData = %v, want the listing error", err)
	}

	if e.Base.Status.Resolved != nil {
		t.Errorf("resolved = %q, want nothing", e.Base.Status.Resolved.Value)
	}

	if len(lister.digestTags) != 0 {
		t.Errorf("digest calls = %v, want none", lister.digestTags)
	}
}

// When no tag satisfies the constraints, the engine fails, since the pin would
// look current while it goes stale, and the digest is never fetched.
func TestCollectDataNoMatchFails(t *testing.T) {
	lister := &fakeLister{tags: []string{ociTag3220, ociTag3238}, digest: digestABC}
	e := transform.New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		OciRepository: &v1alpha1.OciRepository{Name: imageAlpine},
		Policy:        &version.Policy{SemVer: &version.SemVer{Constraints: ">=10.0.0"}},
	}}, krm.NewIndex(nil), lister)

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), imageAlpine+": "+noneSelectable) {
		t.Fatalf("CollectData = %v, want %q naming the image", err, noneSelectable)
	}

	if len(e.Base.Status.Candidates) != 2 {
		t.Errorf("candidates = %d, want 2", len(e.Base.Status.Candidates))
	}

	if len(lister.digestTags) != 0 {
		t.Errorf("digest calls = %v, want none", lister.digestTags)
	}
}

// The default filter drops non-semver tags before the policy runs, and the
// digest is fetched for the winner only.
func TestCollectDataFiltersNonSemverTags(t *testing.T) {
	lister := &fakeLister{
		tags:   []string{"latest", "edge", ociTag3220, ociTag3238, "20260101"},
		digest: digestABC,
	}
	e := newEngine(lister)

	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	if tags := tagsOf(e.Base.Status.Candidates); !slices.Equal(tags,
		[]string{ociTag3220, ociTag3238}) {
		t.Errorf("candidates = %v, want [3.22.0 3.23.8]", tags)
	}

	if !slices.Equal(lister.digestTags, []string{ociTag3238}) {
		t.Errorf("digest calls = %v, want [3.23.8]", lister.digestTags)
	}
}

// A user filter narrows the candidates to a release line.
func TestCollectDataHonoursFilterRegExp(t *testing.T) {
	e := transform.New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		OciRepository: &v1alpha1.OciRepository{Name: imageAlpine},
		Filter:        &version.Filter{RegExp: &version.RegExp{Expr: `^3\.22\.\d+$`}},
	}}, krm.NewIndex(nil),
		&fakeLister{tags: []string{ociTag3220, "3.22.4", ociTag3238}, digest: digestABC})

	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	resolved := e.Base.Status.Resolved
	if resolved == nil || e.Base.ValueFn(resolved.Data) != "3.22.4@"+digestABC {
		t.Fatalf("resolved = %v, want 3.22.4@%s", resolved, digestABC)
	}
}

// An invalid filter regex fails the engine instead of being ignored, and nothing is listed.
func TestCollectDataFailsOnInvalidFilter(t *testing.T) {
	e := transform.New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		OciRepository: &v1alpha1.OciRepository{Name: imageAlpine},
		Filter:        &version.Filter{RegExp: &version.RegExp{Expr: "("}},
	}}, krm.NewIndex(nil), &fakeLister{listErr: errors.New("listed")})

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), "invalid filter regexp") {
		t.Fatalf("CollectData = %v, want an invalid filter error", err)
	}
}

func TestNewSelectors(t *testing.T) {
	const image = "gcr.io/distroless/base"

	targets := []krm.TargetSelector{{Name: "web"}, {Path: "deploy.yaml"}}
	e := transform.New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		OciRepository: &v1alpha1.OciRepository{Name: image},
		Targets:       targets,
		Paths:         []string{"spec.image"},
	}}, krm.NewIndex(nil), nil)

	if !reflect.DeepEqual(e.Base.Selectors, targets) {
		t.Errorf("selectors = %+v, want %+v", e.Base.Selectors, targets)
	}

	if e.Base.Name != image {
		t.Errorf("name = %q", e.Base.Name)
	}

	if !slices.Equal(e.Base.Paths, []string{"spec.image"}) {
		t.Errorf("paths = %v", e.Base.Paths)
	}

	// Without targets, one match-all selector is used.
	if got := newEngine(nil).Base.Selectors; !reflect.DeepEqual(got, []krm.TargetSelector{{}}) {
		t.Errorf("default selectors = %+v, want one empty selector", got)
	}
}

// Without a digest the setter value is the bare tag.
func TestValueFnWithoutDigest(t *testing.T) {
	e := newEngine(nil)
	if got := e.Base.ValueFn(&provider.OciMetadata{Tag: ociTag3238}); got != ociTag3238 {
		t.Errorf("value = %q, want 3.23.8", got)
	}

	if got := e.Base.NameFn(&provider.OciMetadata{Tag: ociTag3238}); got != ociTag3238 {
		t.Errorf("name = %q, want 3.23.8", got)
	}
}

func TestEngineDefaultFillsConfig(t *testing.T) {
	tr := &v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		OciRepository: &v1alpha1.OciRepository{Name: imageAlpine},
	}}
	e := transform.New(tr, krm.NewIndex(nil), nil)
	tr.Spec.Filter = nil
	tr.Spec.Policy = nil

	if err := e.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if tr.Spec.Filter == nil || tr.Spec.Policy == nil {
		t.Errorf("spec = %+v, want filter and policy defaulted", tr.Spec)
	}
}

// An image with no tags fails, as a tag pattern that matches nothing does, and
// fetches no digest.
func TestCollectDataNoTagsFails(t *testing.T) {
	lister := &fakeLister{digest: digestABC}
	e := newEngine(lister)

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), noneSelectable) {
		t.Fatalf("CollectData = %v, want %q", err, noneSelectable)
	}

	if len(lister.digestTags) != 0 {
		t.Errorf("digest calls = %v, want none", lister.digestTags)
	}
}
