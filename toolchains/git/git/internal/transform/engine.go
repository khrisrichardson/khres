// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"fmt"
	"regexp"
	"slices"

	"github.com/Masterminds/semver/v3"

	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/auth"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version/policy"
)

var _ ktransform.Engine = (*GitEngine)(nil)

// GitEngine coordinates Git-specific data collection and KRM mutation.
type GitEngine struct {
	// Base is the generic mutation engine, parameterized with Git metadata so
	// setters can read Git-specific fields.
	Base *ktransform.BaseEngine[*provider.GitMetadata]

	// Config is the source Transformer resource.
	Config *v1alpha1.Transformer

	// Lister lists the remote's references; tests may inject a mock.
	Lister provider.Lister

	// FilterRe is the compiled Spec.Filter.RegExp. It pre-filters candidates in
	// CollectData and is passed to BaseEngine.Process so FormatVersion can derive
	// semver components from tag names such as "kustomize/v5.8.1".
	FilterRe *regexp.Regexp

	// filterErr records an invalid filter expression, which CollectData reports:
	// without its filter the engine would track every tag.
	filterErr error
}

// NewGitEngine applies API defaults to t and builds an engine for its targets in idx.
func NewGitEngine(t *v1alpha1.Transformer, idx *krm.Index) *GitEngine {
	_ = t.Default()

	nameFn := func(m *provider.GitMetadata) string {
		return m.Ref.Name().Short()
	}

	// Default() sets Filter.RegExp for every transformer not pinned to a ref name.
	var filterRe *regexp.Regexp
	var filterErr error
	if f := t.Spec.Filter; f != nil && f.RegExp != nil && f.RegExp.Expr != "" {
		if filterRe, filterErr = regexp.Compile(f.RegExp.Expr); filterErr != nil {
			filterErr = fmt.Errorf("invalid filter regexp %q: %w", f.RegExp.Expr, filterErr)
		}
	}

	internalStatus := &version.Status[*provider.GitMetadata]{}

	// A branch's head moves on purpose, and that move is the update, so a
	// Transformer that tracks one never fails on it.
	mutable := t.Spec.MutableTags || t.Spec.GitRepository.Ref.Type == "branch"

	return &GitEngine{
		Config:    t,
		FilterRe:  filterRe,
		filterErr: filterErr,
		Base: &ktransform.BaseEngine[*provider.GitMetadata]{
			Name:            t.Spec.GitRepository.URL,
			Index:           idx,
			Selectors:       slices.Clone(t.Spec.Targets),
			Paths:           t.Spec.Paths,
			NameFn:          nameFn,
			MutableTags:     mutable,
			TagSuffixes:     v1alpha1.TagSuffixes,
			ContentSuffixes: v1alpha1.ContentSuffixes,
			// Nil for a pinned ref, which CollectData resolves itself.
			SelectionPolicy: policy.New(t.Spec.Policy, nameFn),
			Status:          internalStatus,
		},
	}
}

// Default implements core.DataCollector.
func (e *GitEngine) Default() error {
	return e.Config.Default()
}

// CollectData implements core.DataCollector. A repository that cannot be listed, or whose
// references select no version, fails, whether or not a file names it, since skipping it
// would leave its pins looking current.
func (e *GitEngine) CollectData(ctx context.Context) error {
	spec := e.Config.Spec.GitRepository
	if e.filterErr != nil {
		return fmt.Errorf("%s: %w", spec.URL, e.filterErr)
	}

	if e.Lister == nil {
		e.Lister = &provider.RemoteLister{
			Auth: auth.ResolveGitAuth(ctx, spec.URL),
		}
	}

	rfs, err := e.Lister.List(ctx, spec)
	if err != nil {
		return fmt.Errorf("git fetch failed for %s: %w", spec.URL, err)
	}

	var candidates []*provider.GitMetadata
	for _, rf := range rfs {
		candidates = append(candidates, &provider.GitMetadata{Ref: rf})
	}

	listed := candidates
	candidates = ktransform.FilterCandidates(
		candidates,
		func(m *provider.GitMetadata) string { return m.Ref.Name().Short() },
		e.Config.Spec.Filter,
		e.FilterRe,
	)

	// An explicit ref name pins the result to that branch, tag or commit hash, whatever the
	// policy, which could not order a branch name or a hash.
	if spec.Ref != nil && spec.Ref.Name != "" {
		i := slices.IndexFunc(candidates, func(m *provider.GitMetadata) bool {
			return m.Ref.Name().Short() == spec.Ref.Name || m.Ref.Hash().String() == spec.Ref.Name
		})
		if i < 0 {
			return fmt.Errorf("explicit pin %q not found in repository %s", spec.Ref.Name, spec.URL)
		}
		klog.V(2).InfoS("resolved explicit pin", "url", spec.URL, "ref", spec.Ref.Name)

		pinned := candidates[i]
		// SemVer is set only when the ref name parses as one, as for a pinned tag.
		sv, _ := semver.NewVersion(pinned.Ref.Name().Short())
		resolved := &version.Version[*provider.GitMetadata]{
			Value: spec.Ref.Name, SemVer: sv, Data: pinned,
		}
		e.Base.Status.Candidates = []*provider.GitMetadata{pinned}
		e.Base.Status.Resolved, e.Base.Status.Latest = resolved, resolved
		return nil
	}

	// A repository whose tags all carry a prefix or a date, such as "helm-chart-4.12.0" or
	// "2026_06_11.a9c61ff", matches no default SemVer filter; its versions are read out of the
	// tag names instead.
	if len(candidates) == 0 && usesDefaultSemVer(e.Config) {
		resolved, latest, tagErr := resolveFromTagNames(
			listed, e.Config.Spec.Policy.SemVer.Constraints)
		if tagErr != nil {
			return fmt.Errorf("%s: %w", spec.URL, tagErr)
		}
		if resolved != nil {
			klog.V(2).InfoS("resolved a version from tag names", "url", spec.URL,
				"tag", resolved.Data.Ref.Name().Short(), "version", resolved.SemVer.Original())
			e.Base.Status.Candidates = listed
			e.Base.Status.Resolved, e.Base.Status.Latest = resolved, latest
			return nil
		}
	}

	e.Base.Status.Candidates = candidates
	return e.Base.Resolve(e.FilterRe)
}

// Apply implements ktransform.Engine: it writes the resolved version into the resources the
// engine targets in items. FilterRe lets FormatVersion read the semver components of
// structured tag names such as "kustomize/v5.8.1".
func (e *GitEngine) Apply(items []*yaml.RNode) error {
	return e.Base.Process(items, e.FilterRe)
}

// Results implements ktransform.Engine.
func (e *GitEngine) Results() []*framework.Result {
	return e.Base.Results()
}

// Target implements ktransform.Engine.
func (e *GitEngine) Target(path string) {
	e.Base.Selectors = append(e.Base.Selectors, krm.TargetSelector{Path: path})
}

// Versions returns the resolved and latest versions, each as its SemVer string when it parsed
// as one and as its name otherwise, or "" when there is none.
func (e *GitEngine) Versions() (resolved, latest string) {
	if v := e.Base.Status.Resolved; v != nil {
		resolved = semverString(v)
	}
	if v := e.Base.Status.Latest; v != nil {
		latest = semverString(v)
	}
	return resolved, latest
}

// semverString returns the original semver string when v parsed as one, otherwise
// the raw name. The semver form drops tag prefixes such as
// "trivy-operator-polr-adapter-0.10.2" so callers can parse it with semver.NewVersion.
func semverString(v *version.Version[*provider.GitMetadata]) string {
	if v.SemVer != nil {
		return v.SemVer.Original()
	}
	return v.Value
}
