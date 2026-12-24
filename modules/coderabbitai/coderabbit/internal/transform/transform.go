// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform keeps CodeRabbit CLI release pins in KRM resources current.
package transform

import (
	"context"
	"regexp"
	"slices"
	"time"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api"
	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/internal/provider"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// releaseSignature matches the documented setter form, the URL of an archive of
// the latest release
// (${https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip}),
// capturing the URL without a suffix such as :tag or @digest.
var releaseSignature = regexp.MustCompile(
	`\$\{(https://(?:` + ktransform.HostAlternation(v1alpha1.Hosts) + `)` +
		`/releases/latest/[^/?#:@}]+)(?:[:@][^}]*)?\}`)

// releaseSetter matches any setter that names CodeRabbit's release host, in
// whatever form, so one that releaseSignature does not read fails the run
// instead of being skipped: a pin whose setter resolves to nothing looks current
// while it goes stale.
var releaseSetter = regexp.MustCompile(
	`\$\{(?:https?://)?(?:` + ktransform.HostAlternation(v1alpha1.Hosts) + `)\b[^}]*\}`)

// Option configures the Kind NewKind returns.
type Option = ktransform.Option[provider.Lister]

// WithLister reads versions with lister in place of CodeRabbit's release host,
// such as a fake for a test.
func WithLister(lister provider.Lister) Option {
	return ktransform.WithLister(lister)
}

// NewKind returns the CodeRabbit CLI release transformer, reading releases from
// CodeRabbit's release host unless WithLister gives another lister.
func NewKind(opts ...Option) *ktransform.Kind {
	lister := ktransform.ListerOf[provider.Lister](&provider.HTTP{}, opts)

	return ktransform.NewListKind(ktransform.ListKind[*v1alpha1.Transformer, *provider.Metadata]{
		APIVersion: v1alpha1.Group + "/" + v1alpha1.Version,
		CRD:        api.TransformerCRD,
		Hosts:      v1alpha1.Hosts,
		Signature:  releaseSignature,
		Setter:     releaseSetter,
		Form:       "${" + v1alpha1.Releases + "/latest/<archive>}",
		New: func(t *v1alpha1.Transformer, idx *krm.Index) *ktransform.ListEngine[*provider.Metadata] {
			return New(t, idx, lister)
		},
		Virtual: v1alpha1.NewVirtualTransformer,
	})
}

// New applies defaults to t and returns an engine that reads the CLI's releases
// with lister and writes the selected one's version and archive digest into its
// targets in idx.
func New(
	t *v1alpha1.Transformer, idx *krm.Index, lister provider.Lister,
) *ktransform.ListEngine[*provider.Metadata] {
	_ = t.Default()
	e := ktransform.NewListEngine(t.Name, &ktransform.BaseEngine[*provider.Metadata]{
		Name:            t.Spec.Release.URL,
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
		return lister.List(ctx, t.Spec.Release)
	}
	e.Pick = pickWinner
	// A release replaced on purpose under its version has no older one to wait
	// on: it moves as published.
	if !t.Spec.MutableTags {
		e.Released = func(_ context.Context, m *provider.Metadata) (time.Time, error) {
			return m.Published, nil
		}
	}

	return e
}

// pickWinner returns the highest stable release, a SemVer version with no
// pre-release part, or with none the newest. newest is the newest SemVer
// release, reported when it is not the winner; ok is false when no release has
// a SemVer version.
func pickWinner(candidates []*provider.Metadata) (winner, newest *provider.Metadata, ok bool) {
	return ktransform.StableOrNewest(candidates,
		func(m *provider.Metadata) string { return m.Tag },
		func(*provider.Metadata) bool { return true })
}
