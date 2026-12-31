// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform keeps npm package version pins in KRM resources current.
package transform

import (
	"context"
	"regexp"
	"slices"
	"time"

	"github.com/Masterminds/semver/v3"

	gtransform "github.com/khrisrichardson/khres/modules/git/git/pkg/transform"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/npm/cli/api"
	"github.com/khrisrichardson/khres/modules/npm/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/npm/cli/internal/provider"
)

// aliasHosts are the other hosts npm serves packages on, and npm.js, as npm is
// often misnamed, none of which a setter may name.
var aliasHosts = []string{"npmjs.com", "npmjs.org", "www.npmjs.org", hosts.Npm, "npm.js"}

// Option configures the Kind NewKind returns.
type Option = ktransform.Option[provider.Lister]

// WithLister reads versions with lister in place of npm's own registry, such as
// a fake for a test.
func WithLister(lister provider.Lister) Option {
	return ktransform.WithLister(lister)
}

// NewKind returns the npm transformer, reading versions from the registry npm's
// own registry setting gives, as registry.Registry documents, unless WithLister
// gives another lister.
func NewKind(opts ...Option) *ktransform.Kind {
	lister := ktransform.ListerOf[provider.Lister](&provider.Registry{}, opts)

	return ktransform.NewListKind(ktransform.ListKind[*v1alpha1.Transformer, *provider.Metadata]{
		APIVersion: v1alpha1.Group + "/" + v1alpha1.Version,
		CRD:        api.TransformerCRD,
		Hosts:      v1alpha1.Hosts,
		// A package page, ${https://www.npmjs.com/package/markdownlint-cli2}, or
		// @scope/name for a scoped package, with an optional suffix such as ?name. The
		// shared discovery pattern stops at @, which a scoped package name starts with.
		Signature: regexp.MustCompile(`\$\{(https://` + regexp.QuoteMeta(v1alpha1.PackageHost) +
			`/package/(?:@[^/?#}]+/)?[^/?#@}]+)(?:\?[^}]+)?\}`),
		// Any setter on npm's hosts, those it names packages on as well, so one in
		// another form fails the run instead of being skipped.
		Setter: ktransform.HostSetter(slices.Concat(v1alpha1.Hosts, aliasHosts)),
		Form:   "${https://www.npmjs.com/package/<name>}",
		New: func(t *v1alpha1.Transformer, idx *krm.Index) *ktransform.ListEngine[*provider.Metadata] {
			return New(t, idx, lister)
		},
		Virtual: v1alpha1.NewVirtualTransformer,
	})
}

// New applies defaults to t and returns an engine that reads its package's versions
// with lister and writes the selected one into its targets in idx.
func New(
	t *v1alpha1.Transformer, idx *krm.Index, lister provider.Lister,
) *ktransform.ListEngine[*provider.Metadata] {
	_ = t.Default()
	name := func(m *provider.Metadata) string { return m.Version }
	e := ktransform.NewListEngine(t.Name, &ktransform.BaseEngine[*provider.Metadata]{
		Name:      t.Spec.NpmPackage.URL,
		Index:     idx,
		Selectors: slices.Clone(t.Spec.Targets),
		Paths:     t.Spec.Paths,
		NameFn:    name,
		Status:    &version.Status[*provider.Metadata]{},
	}, t.Spec.Filter, t.Spec.Policy)
	e.Defaults = t.Default
	e.List = func(ctx context.Context) ([]*provider.Metadata, error) {
		return lister.List(ctx, t.Spec.NpmPackage)
	}
	e.Cap = gtransform.Cap(idx, t.Spec.GitRef, name)
	e.Pick = pickWinner
	e.Released = func(_ context.Context, m *provider.Metadata) (time.Time, error) {
		return m.Published, nil
	}
	pkg := t.Spec.NpmPackage.Name
	e.Vulnerable = func(ctx context.Context, versions []string) (map[string][]string, error) {
		return osv.Versions(ctx, fetch.RetryClient, osv.Npm, pkg, versions)
	}

	return e
}

// pickWinner returns the version the latest dist-tag names, when it is still a candidate;
// or else the highest stable candidate; or else, with no stable one, the newest, as npm
// install would choose. newest is the newest candidate, pre-releases included, reported
// when it is not the winner.
func pickWinner(candidates []*provider.Metadata) (winner, newest *provider.Metadata, ok bool) {
	winner, newest, ok = ktransform.StableOrNewest(candidates,
		func(m *provider.Metadata) string { return m.Version }, nil)
	for _, m := range candidates {
		if m.Latest {
			if _, err := semver.NewVersion(m.Version); err == nil {
				return m, newest, true
			}
		}
	}

	return winner, newest, ok
}
