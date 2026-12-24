// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform keeps crate version pins in KRM resources current.
package transform

import (
	"context"
	"regexp"
	"slices"
	"time"

	gtransform "github.com/khrisrichardson/khres/modules/git/git/pkg/transform"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/provider"
)

// aliasHosts are the other hosts crates.io serves crates from, which a setter
// must not name.
var aliasHosts = []string{"www.crates.io", "index.crates.io", "static.crates.io"}

// Option configures the Kind NewKind returns.
type Option = ktransform.Option[provider.Lister]

// WithLister reads versions with lister in place of the crates.io sparse index, such as
// a fake for a test.
func WithLister(lister provider.Lister) Option {
	return ktransform.WithLister(lister)
}

// NewKind returns the crates.io transformer, reading versions from the crates.io
// sparse index unless WithLister gives another lister.
func NewKind(opts ...Option) *ktransform.Kind {
	lister := ktransform.ListerOf[provider.Lister](&provider.Index{}, opts)

	return ktransform.NewListKind(ktransform.ListKind[*v1alpha1.Transformer, *provider.Metadata]{
		APIVersion: v1alpha1.Group + "/" + v1alpha1.Version,
		CRD:        api.TransformerCRD,
		Hosts:      v1alpha1.Hosts,
		// A crate page, ${https://crates.io/crates/taplo-cli}, with an optional
		// suffix such as ?name.
		Signature: regexp.MustCompile(`\$\{(https://` + regexp.QuoteMeta(v1alpha1.CrateHost) +
			`/crates/[A-Za-z][A-Za-z0-9_-]*)(?:\?[^}]+)?\}`),
		// Any setter on crates.io's hosts, those it serves crates from as well, so
		// one in another form fails the run instead of being skipped.
		Setter: ktransform.HostSetter(slices.Concat(v1alpha1.Hosts, aliasHosts)),
		Form:   "${https://crates.io/crates/<name>}",
		New: func(t *v1alpha1.Transformer, idx *krm.Index) *ktransform.ListEngine[*provider.Metadata] {
			return New(t, idx, lister)
		},
		Virtual: v1alpha1.NewVirtualTransformer,
	})
}

// New applies defaults to t and returns an engine that reads its crate's versions
// with lister and writes the selected one into its targets in idx.
func New(
	t *v1alpha1.Transformer, idx *krm.Index, lister provider.Lister,
) *ktransform.ListEngine[*provider.Metadata] {
	_ = t.Default()
	name := func(m *provider.Metadata) string { return m.Version }
	e := ktransform.NewListEngine(t.Name, &ktransform.BaseEngine[*provider.Metadata]{
		Name:      t.Spec.Crate.URL,
		Index:     idx,
		Selectors: slices.Clone(t.Spec.Targets),
		Paths:     t.Spec.Paths,
		NameFn:    name,
		Status:    &version.Status[*provider.Metadata]{},
	}, t.Spec.Filter, t.Spec.Policy)
	e.Defaults = t.Default
	e.List = func(ctx context.Context) ([]*provider.Metadata, error) {
		return lister.List(ctx, t.Spec.Crate)
	}
	e.Cap = gtransform.Cap(idx, t.Spec.GitRef, name)
	e.Pick = pickWinner
	e.Released = func(_ context.Context, m *provider.Metadata) (time.Time, error) {
		return m.Published, nil
	}
	pkg := t.Spec.Crate.Name
	e.Vulnerable = func(ctx context.Context, versions []string) (map[string][]string, error) {
		return osv.Versions(ctx, fetch.RetryClient, osv.CratesIO, pkg, versions)
	}

	return e
}

// pickWinner returns the highest stable candidate, or, with no stable one, the
// newest, as cargo install would choose. newest is the newest candidate,
// pre-releases included, reported when it is not the winner.
func pickWinner(candidates []*provider.Metadata) (winner, newest *provider.Metadata, ok bool) {
	versionOf := func(m *provider.Metadata) string { return m.Version }

	return ktransform.StableOrNewest(candidates, versionOf, nil)
}
