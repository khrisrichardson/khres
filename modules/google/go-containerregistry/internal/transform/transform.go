// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform keeps container image pins in KRM resources at the newest
// tag that matches a filter and policy, pinned to its digest.
package transform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	gtransform "github.com/khrisrichardson/khres/modules/git/git/pkg/transform"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/provider"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// form is the setter form the transformer reads.
const form = "${<registry>/<image>}, optionally ending in :tag, @digest, :tag@digest, " +
	"?name, ?name:tag, ?name@digest, ?name:tag@digest or ?annotation/<key>"

// Option configures the Kind NewKind returns.
type Option = ktransform.Option[provider.Lister]

// WithLister reads versions with lister in place of the in-process provider.RemoteLister, such as
// a fake for a test.
func WithLister(lister provider.Lister) Option {
	return ktransform.WithLister(lister)
}

// NewKind returns the container image transformer, reading tags and digests with
// the in-process provider.RemoteLister unless WithLister gives another.
func NewKind(opts ...Option) *ktransform.Kind {
	lister := ktransform.ListerOf[provider.Lister](&provider.RemoteLister{}, opts)
	hosts := ktransform.HostAlternation(v1alpha1.Hosts)

	return ktransform.NewListKind(ktransform.ListKind[*v1alpha1.Transformer, *provider.OciMetadata]{
		APIVersion: v1alpha1.Group + "/" + v1alpha1.Version,
		CRD:        api.TransformerCRD,
		Hosts:      v1alpha1.Hosts,
		// An image on one of v1alpha1.Hosts, ${docker.io/alpine}, with an optional suffix
		// such as :tag or ?name:tag@digest.
		Signature: regexp.MustCompile(
			`\$\{((?:` + hosts + `)/[^?#:@}]+)(?::[^}]+|@[^}]+|\?[^}]+)?\}`),
		Setter: regexp.MustCompile(
			`\$\{(?i:(?:[a-z0-9]+://)?(?:www\.)?(?:` + hosts + `))(?:[/:@?#][^}]*)?\}`),
		Form: form,
		New: func(t *v1alpha1.Transformer, idx *krm.Index) *ktransform.ListEngine[*provider.OciMetadata] {
			return New(t, idx, lister)
		},
		Virtual: v1alpha1.NewVirtualTransformer,
	})
}

// New applies defaults to t and returns an engine that lists its image's tags
// with lister, pins the selected one to its digest and writes it, as tag@digest,
// into its targets in idx.
func New(
	t *v1alpha1.Transformer, idx *krm.Index, lister provider.Lister,
) *ktransform.ListEngine[*provider.OciMetadata] {
	_ = t.Default()
	name := func(m *provider.OciMetadata) string { return m.Tag }
	base := &ktransform.BaseEngine[*provider.OciMetadata]{
		Name:            t.Spec.OciRepository.Name,
		Index:           idx,
		Selectors:       slices.Clone(t.Spec.Targets),
		Paths:           t.Spec.Paths,
		NameFn:          name,
		ValueFn:         value,
		MutableTags:     t.Spec.MutableTags,
		TagSuffixes:     v1alpha1.TagSuffixes,
		ContentSuffixes: v1alpha1.ContentSuffixes,
		Status:          &version.Status[*provider.OciMetadata]{},
	}
	// The Transformer's name, or, for one that has none, its image, names it in errors.
	e := ktransform.NewListEngine(
		cmp.Or(t.Name, t.Spec.OciRepository.Name), base, t.Spec.Filter, t.Spec.Policy)
	e.Defaults = t.Default
	e.List = func(ctx context.Context) ([]*provider.OciMetadata, error) {
		return lister.List(ctx, t.Spec.OciRepository)
	}
	e.Cap = gtransform.Cap(idx, t.Spec.GitRef, name)
	e.Resolved = func(ctx context.Context, winner *provider.OciMetadata) error {
		if err := fetchDigest(ctx, lister, t.Spec.OciRepository, winner); err != nil {
			return err
		}

		keys := annotationKeys(idx, t.Name, t.Spec.OciRepository.Name)

		return fetchAnnotations(ctx, lister, t.Spec.OciRepository, winner, keys)
	}
	// A tag its publisher moves on purpose, such as latest, keeps no older build
	// to wait on, so it moves as published.
	if dater, ok := lister.(provider.Dater); ok && !t.Spec.MutableTags {
		e.Released = func(ctx context.Context, m *provider.OciMetadata) (time.Time, error) {
			return dater.Created(ctx, t.Spec.OciRepository, m.Tag)
		}
	}

	return e
}

// value is the setter value of m: its tag pinned to its digest, as in
// "1.26.1@sha256:...", or the bare tag before the digest is known.
func value(m *provider.OciMetadata) string {
	if m.Digest != "" {
		return m.Tag + "@" + m.Digest
	}

	return m.Tag
}

// annotationKeys returns the keys of the ?annotation/<key> setters in idx that
// name one of names, each once and in order, so the manifest is read only for a
// tag whose annotations a setter writes.
func annotationKeys(idx *krm.Index, names ...string) []string {
	var keys []string

	for _, item := range idx.ByGVKName {
		text, err := item.String()
		if err != nil {
			continue
		}

		for _, setter := range setters.Names(text) {
			image, suffix := v1alpha1.SplitSetter(setter)

			key, ok := strings.CutPrefix(suffix, v1alpha1.SuffixAnnotation)
			if ok && slices.Contains(names, image) && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}

	slices.Sort(keys)

	return keys
}

// fetchAnnotations sets the annotations of winner's manifest, read by its digest
// so they are the pinned manifest's, when keys names any. A key the manifest
// does not carry, or a lister that reads no annotations, fails: the setter would
// be left unwritten, its pin looking current while it went stale.
func fetchAnnotations(
	ctx context.Context, lister provider.Lister, repo *v1alpha1.OciRepository,
	winner *provider.OciMetadata, keys []string,
) error {
	if len(keys) == 0 {
		return nil
	}

	annotator, ok := lister.(provider.Annotator)
	if !ok {
		return fmt.Errorf("read the annotations of %s@%s: the lister reads none",
			repo.Name, winner.Digest)
	}

	annotations, err := annotator.Annotations(ctx, repo, winner.Digest)
	if err != nil {
		return fmt.Errorf("read the annotations of %s@%s: %w", repo.Name, winner.Digest, err)
	}

	for _, key := range keys {
		if annotations[key] == "" {
			return fmt.Errorf("%s:%s carries no annotation %s", repo.Name, winner.Tag, key)
		}
	}

	winner.Annotations = annotations

	return nil
}

// fetchDigest pins winner to its digest. A digest that cannot be fetched, such as
// when the registry rate-limits the request, fails: writing the bare tag would
// drop an existing tag@digest pin, and skipping it would leave the pin stale.
func fetchDigest(
	ctx context.Context, lister provider.Lister, repo *v1alpha1.OciRepository,
	winner *provider.OciMetadata,
) error {
	digest, err := lister.Digest(ctx, repo, winner.Tag)
	if err == nil && digest == "" {
		// An empty digest would turn a tag@digest pin into a bare tag, or "tag@".
		err = errors.New("no digest returned")
	}

	if err != nil {
		return fmt.Errorf("fetch digest of %s:%s: %w", repo.Name, winner.Tag, err)
	}

	winner.Digest = digest

	return nil
}
