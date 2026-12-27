// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform keeps Alpine and Wolfi package version pins in KRM resources current.
package transform

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"chainguard.dev/apko/pkg/apk/apk"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api"
	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/internal/provider"
	gtransform "github.com/khrisrichardson/khres/modules/git/git/pkg/transform"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// Option configures the Kind NewKind returns.
type Option = ktransform.Option[provider.Lister]

// WithLister reads versions with lister in place of the repositories' own, such as
// a fake for a test.
func WithLister(lister provider.Lister) Option {
	return ktransform.WithLister(lister)
}

// NewKind returns the apk transformer, listing versions from the repositories'
// own indexes, verified with the embedded keys, unless WithLister gives another
// lister.
func NewKind(opts ...Option) *ktransform.Kind {
	lister := ktransform.ListerOf[provider.Lister](&provider.RemoteLister{}, opts)

	return ktransform.NewListKind(ktransform.ListKind[*v1alpha1.Transformer, *provider.ApkMetadata]{
		APIVersion: v1alpha1.Group + "/" + v1alpha1.Version,
		CRD:        api.TransformerCRD,
		Hosts:      v1alpha1.Hosts,
		// A repository URL whose query names the package
		// (${https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git}),
		// captured with its query and without a metadata suffix such as ?arch.
		Signature: regexp.MustCompile(`\$\{(https?://[^?#}]+\?[^?#}]+)(?:\?[^}]+)?\}`),
		Setter: regexp.MustCompile(`\$\{(?:https?://)?(?:` +
			ktransform.HostAlternation(v1alpha1.Hosts) + `)(?:[/?#:][^}]*)?\}`),
		Form: "${https://pkgs.alpinelinux.org/packages?branch=<branch>&repo=<repo>&name=<name>}, " +
			"or ${https://packages.wolfi.dev/os?name=<name>} for Wolfi",
		New: func(t *v1alpha1.Transformer, idx *krm.Index) *ktransform.ListEngine[*provider.ApkMetadata] {
			return New(t, idx, lister)
		},
		Virtual: v1alpha1.NewVirtualTransformer,
	})
}

// New applies defaults to t and returns an engine that reads its package's versions
// with lister and writes the selected one into its targets in idx.
func New(
	t *v1alpha1.Transformer, idx *krm.Index, lister provider.Lister,
) *ktransform.ListEngine[*provider.ApkMetadata] {
	_ = t.Default()
	e := ktransform.NewListEngine(t.Name, &ktransform.BaseEngine[*provider.ApkMetadata]{
		Name:      t.Spec.ApkRepository.URL,
		Index:     idx,
		Selectors: slices.Clone(t.Spec.Targets),
		Paths:     t.Spec.Paths,
		NameFn:    func(m *provider.ApkMetadata) string { return m.Version },
		Status:    &version.Status[*provider.ApkMetadata]{},
	}, t.Spec.Filter, nil) // apk's ordering picks: Validate admits no policy
	e.Defaults = t.Default
	e.List = func(ctx context.Context) ([]*provider.ApkMetadata, error) {
		return lister.List(ctx, t.Spec.ApkRepository)
	}
	e.Cap = gtransform.Cap(idx, t.Spec.GitRef, upstreamVersion)
	e.Pick = pickWinner
	e.OwnOrder = true // apk's, which reads the -r1 of 1.2.3-r1 as a later build
	e.Released = func(_ context.Context, m *provider.ApkMetadata) (time.Time, error) {
		return m.Built, nil
	}
	e.Vulnerable = vulnerable(t.Spec.ApkRepository)

	return e
}

// upstreamVersion returns a package's version without its Alpine suffix, such as _p1,
// the part a Git release's version compares with.
func upstreamVersion(m *provider.ApkMetadata) string {
	v, _, _ := strings.Cut(m.Version, "_")

	return v
}

// pickWinner returns the highest stable candidate by apk version ordering, or, with no
// stable one, the latest, as apk would choose. latest is the latest candidate,
// pre-releases included, reported when it is not the winner.
func pickWinner(
	candidates []*provider.ApkMetadata,
) (winner, latest *provider.ApkMetadata, ok bool) {
	for _, m := range candidates {
		v := m.Version
		if latest == nil || compareApk(v, latest.Version) > 0 {
			latest = m
		}

		if isApkStable(v) && (winner == nil || compareApk(v, winner.Version) > 0) {
			winner = m
		}
	}

	if winner == nil {
		winner = latest
	}

	return winner, latest, winner != nil
}

// compareApk orders two apk versions as apk version -t does, with apko's port of
// apk-tools' rules; a version apk cannot parse falls back to string order.
func compareApk(v1, v2 string) int {
	ver1, err1 := apk.ParseVersion(v1)

	ver2, err2 := apk.ParseVersion(v2)
	if err1 != nil || err2 != nil {
		return strings.Compare(v1, v2)
	}

	return apk.CompareVersions(ver1, ver2)
}

// isApkStable reports whether v carries no Alpine pre-release suffix.
func isApkStable(v string) bool {
	low := strings.ToLower(v)

	return !strings.Contains(low, "_rc") &&
		!strings.Contains(low, "_alpha") &&
		!strings.Contains(low, "_beta") &&
		!strings.Contains(low, "_pre")
}

// alpineRelease matches an Alpine Linux release branch, such as v3.23, the
// branches osv.dev has an ecosystem for.
var alpineRelease = regexp.MustCompile(`^v\d+\.\d+$`)

// vulnerable returns the ListEngine Vulnerable of r's package, as osv.dev knows
// its vulnerabilities, or nil for an Alpine branch osv.dev has no ecosystem for,
// such as edge.
func vulnerable(
	r *v1alpha1.ApkRepository,
) func(ctx context.Context, versions []string) (map[string][]string, error) {
	var ecosystem string

	switch {
	case v1alpha1.IsWolfi(r):
		ecosystem = osv.Wolfi
	case alpineRelease.MatchString(r.Branch):
		ecosystem = osv.Alpine(r.Branch)
	default:
		return nil
	}

	name := r.Name

	return func(ctx context.Context, versions []string) (map[string][]string, error) {
		return osv.Versions(ctx, fetch.RetryClient, ecosystem, name, versions)
	}
}
