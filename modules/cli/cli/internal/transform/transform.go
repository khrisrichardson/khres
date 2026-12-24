// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform keeps GitHub release asset pins in KRM resources current.
package transform

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/khrisrichardson/khres/modules/cli/cli/api"
	"github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/cli/cli/internal/provider"
	gtransform "github.com/khrisrichardson/khres/modules/git/git/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// releaseSignature matches the documented setter form, the URL GitHub serves an asset of
// the latest release at
// (${https://github.com/example/tool/releases/latest/download/tool-linux-amd64}),
// capturing the URL without a suffix such as :tag, @digest or ?asset.
var releaseSignature = regexp.MustCompile(
	`\$\{(https://(?:` + ktransform.HostAlternation(v1alpha1.Hosts) + `)` +
		`/[A-Za-z0-9-]+/[A-Za-z0-9._-]+/releases/latest/download/` +
		`[^/?#:@}]+)(?:[:@?][^}]*)?\}`)

// releaseSetter matches any setter that names GitHub releases, in whatever form, so one
// that releaseSignature does not read fails the run instead of being skipped: a pin whose
// setter resolves to nothing looks current while it goes stale.
var releaseSetter = regexp.MustCompile(
	`\$\{(?:https?://)?(?:www\.)?(?:` + ktransform.HostAlternation(v1alpha1.Hosts) +
		`)/[^/}]+/[^/}]+/releases\b[^}]*\}`)

// Option configures the Kind NewKind returns.
type Option = ktransform.Option[provider.Lister]

// WithLister reads versions with lister in place of GitHub's API, such as
// a fake for a test.
func WithLister(lister provider.Lister) Option {
	return ktransform.WithLister(lister)
}

// NewKind returns the GitHub release transformer, listing releases through
// GitHub's API unless WithLister gives another lister.
func NewKind(opts ...Option) *ktransform.Kind {
	lister := ktransform.ListerOf[provider.Lister](&provider.GitHub{}, opts)

	return ktransform.NewListKind(ktransform.ListKind[*v1alpha1.Transformer, *provider.Metadata]{
		APIVersion: v1alpha1.Group + "/" + v1alpha1.Version,
		CRD:        api.TransformerCRD,
		Hosts:      v1alpha1.Hosts,
		Signature:  releaseSignature,
		Setter:     releaseSetter,
		Form:       "${https://github.com/<owner>/<repo>/releases/latest/download/<asset>}",
		New: func(t *v1alpha1.Transformer, idx *krm.Index) *ktransform.ListEngine[*provider.Metadata] {
			return New(t, idx, lister)
		},
		Virtual: v1alpha1.NewVirtualTransformer,
	})
}

// New applies defaults to t and returns an engine that reads its repository's releases
// with lister and writes the selected one's tag and asset digest into its targets in idx.
func New(
	t *v1alpha1.Transformer, idx *krm.Index, lister provider.Lister,
) *ktransform.ListEngine[*provider.Metadata] {
	_ = t.Default()
	e := ktransform.NewListEngine(t.Name, &ktransform.BaseEngine[*provider.Metadata]{
		Name:            t.Spec.GitHubRelease.URL,
		Index:           idx,
		Selectors:       slices.Clone(t.Spec.Targets),
		Paths:           t.Spec.Paths,
		NameFn:          func(m *provider.Metadata) string { return m.Tag },
		ValueFn:         func(m *provider.Metadata) string { return m.Tag + "@" + m.Digest },
		MutableTags:     t.Spec.MutableTags,
		TagSuffixes:     v1alpha1.TagSuffixes,
		ContentSuffixes: v1alpha1.ContentSuffixes,
		Status:          &version.Status[*provider.Metadata]{},
	}, t.Spec.Filter, t.Spec.Policy)
	e.Defaults = t.Default
	e.List = func(ctx context.Context) ([]*provider.Metadata, error) {
		return lister.List(ctx, t.Spec.GitHubRelease)
	}

	e.Pick = pickWinner
	if f := t.Spec.Follows; f != nil {
		e.Cap = follow(idx, f)
		e.Base.Why = ktransform.Reason{
			Kind:   ktransform.ReasonFollows,
			Detail: fmt.Sprintf("%s's %s names it under %s", f.GitRef, f.File, f.Key),
		}
	}
	// A release under a tag its publisher moves on purpose replaces the one
	// before, so there is no older one to wait on: it moves as published. One
	// that follows another pin waits as that pin does.
	if !t.Spec.MutableTags && t.Spec.Follows == nil {
		e.Released = func(_ context.Context, m *provider.Metadata) (time.Time, error) {
			return m.Published, nil
		}
	}

	return e
}

// pickWinner returns the highest stable release: a SemVer tag with no pre-release part,
// on a release GitHub does not mark a pre-release. With no stable one it returns the
// newest. newest is the newest SemVer release, reported when it is not the winner; ok is
// false when no release has a SemVer tag.
func pickWinner(candidates []*provider.Metadata) (winner, newest *provider.Metadata, ok bool) {
	return ktransform.StableOrNewest(candidates,
		func(m *provider.Metadata) string { return m.Tag },
		func(m *provider.Metadata) bool { return !m.Prerelease })
}

// follow returns the Cap of a Transformer that follows f: it keeps the candidate whose
// tag the file f names holds under its key, at the commit f's gitRef resolves to, and
// fails when the file names none, or a release that is no candidate.
func follow(
	idx *krm.Index, f *v1alpha1.Follows,
) func(ctx context.Context, candidates []*provider.Metadata) ([]*provider.Metadata, error) {
	return func(ctx context.Context, candidates []*provider.Metadata) ([]*provider.Metadata, error) {
		contents, err := gtransform.FileAt(ctx, idx, f.GitRef, f.File)
		if err != nil {
			return nil, err
		}

		var values map[string]any
		if err = json.Unmarshal(contents, &values); err != nil {
			return nil, fmt.Errorf("follows %s: %w", f.File, err)
		}

		tag, _ := values[f.Key].(string)
		if tag == "" {
			return nil, fmt.Errorf("follows %s: no string under %s", f.File, f.Key)
		}

		i := slices.IndexFunc(candidates, func(m *provider.Metadata) bool { return m.Tag == tag })
		if i < 0 {
			return nil, fmt.Errorf("follows %s: %s names %s, which is no candidate release",
				f.File, f.Key, tag)
		}

		return candidates[i : i+1], nil
	}
}
