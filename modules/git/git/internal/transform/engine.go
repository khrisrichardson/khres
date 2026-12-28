// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/go-git/go-git/v5/plumbing"

	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/internal/auth"
	"github.com/khrisrichardson/khres/modules/git/git/internal/provider"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version/policy"
)

var (
	_ ktransform.Engine   = (*GitEngine)(nil)
	_ ktransform.Follower = (*GitEngine)(nil)
)

// Reference types of v1alpha1.GitRef.Type other than the default, tag.
const (
	refTypeBranch = "branch"
	refTypeCommit = "commit"
)

// GitEngine coordinates Git-specific data collection and KRM mutation.
type GitEngine struct {
	// Base is the generic mutation engine, parameterized with Git metadata so
	// setters can read Git-specific fields.
	Base *ktransform.BaseEngine[*provider.GitMetadata]

	// Config is the source Transformer resource.
	Config *v1alpha1.Transformer

	// Lister lists the remote's references; tests may inject a mock.
	Lister provider.Lister

	// Dater dates them, for the release-age floor; tests may inject a mock.
	Dater provider.Dater

	// FilterRe is the compiled Spec.Filter.RegExp. It pre-filters candidates in
	// CollectData and is passed to BaseEngine.Process so FormatVersion can derive
	// semver components from tag names such as "kustomize/v5.8.1".
	FilterRe *regexp.Regexp

	// rule is the repository's update rule, nil when it has none, and unruled the
	// policy it has without it.
	rule    *ktransform.UpdateRule
	unruled *version.Policy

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
	var (
		filterRe  *regexp.Regexp
		filterErr error
	)
	if f := t.Spec.Filter; f != nil && f.RegExp != nil && f.RegExp.Expr != "" {
		if filterRe, filterErr = regexp.Compile(f.RegExp.Expr); filterErr != nil {
			filterErr = fmt.Errorf("invalid filter regexp %q: %w", f.RegExp.Expr, filterErr)
		}
	}

	internalStatus := &version.Status[*provider.GitMetadata]{}

	// A branch's head moves on purpose, and that move is the update, so a
	// Transformer that tracks one never fails on it.
	mutable := t.Spec.MutableTags || t.Spec.GitRepository.Ref.Type == refTypeBranch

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

// Follow implements ktransform.Follower. The engine reads its policy from both its
// Transformer and its Base.
func (e *GitEngine) Follow(rule *ktransform.UpdateRule) error {
	cutoff, err := rule.Cutoff()
	if err != nil {
		return err
	}

	if p := rule.Policy(); p != nil || rule.Held {
		e.rule, e.unruled = rule, e.Config.Spec.Policy
		if p != nil {
			e.Config.Spec.Policy = p
			e.Base.SelectionPolicy = policy.New(p, e.Base.NameFn)
		}
	}

	e.Base.ReleasedBefore, e.Base.AllowedVersions = cutoff, rule.AllowedVersions

	return nil
}

// CollectData implements core.DataCollector. A repository that cannot be listed, or whose
// references select no version, fails, whether or not a file names it, since skipping it
// would leave its pins looking current. Under the release-age floor, a pin moves to the
// newest version published by its cutoff, and a branch's to the newest commit on it
// committed by then; one with none is held. A tag or commit pinned by name is not held
// to the floor, since its name says which one, nor is a tag its publisher moves on
// purpose.
func (e *GitEngine) CollectData(ctx context.Context) error {
	spec := e.Config.Spec.GitRepository
	if e.filterErr != nil {
		return fmt.Errorf("%s: %w", spec.URL, e.filterErr)
	}

	e.connect(ctx)

	rfs, err := e.Lister.List(ctx, spec)
	if err != nil {
		return fmt.Errorf("git fetch failed for %s: %w", spec.URL, err)
	}

	var candidates []*provider.GitMetadata
	for _, rf := range rfs {
		candidates = append(candidates, &provider.GitMetadata{Ref: rf})
	}

	listed := candidates
	e.Base.Tagged = taggedCommits(spec.Ref.Type, rfs)
	candidates = ktransform.FilterCandidates(
		candidates,
		func(m *provider.GitMetadata) string { return m.Ref.Name().Short() },
		e.Config.Spec.Filter,
		e.FilterRe,
	)

	// An explicit ref name pins the result to that branch, tag or commit hash, whatever the
	// policy, which could not order a branch name or a hash.
	if spec.Ref != nil && spec.Ref.Name != "" {
		return e.collectPinned(ctx, candidates)
	}

	if len(candidates) == 0 && usesDefaultSemVer(e.Config) {
		if found, err := e.collectTagNames(ctx, listed); found || err != nil {
			return err
		}
	}

	e.Base.Status.Candidates = candidates
	if held, err := e.heldByRule(candidates); held || err != nil {
		return err
	}

	if err := e.Base.Resolve(e.FilterRe); err != nil {
		return err
	}

	return e.oldEnough(ctx, candidates, func(c []*provider.GitMetadata) (
		*version.Version[*provider.GitMetadata], error,
	) {
		w, _, err := e.Base.SelectionPolicy.Apply(c, e.FilterRe)

		return w, err
	})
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

// connect gives e the remote's own Lister and Dater, where a test gave none.
func (e *GitEngine) connect(ctx context.Context) {
	if e.Lister != nil && e.Dater != nil {
		return
	}

	url := e.Config.Spec.GitRepository.URL

	a := auth.ResolveGitAuth(ctx, url)
	if e.Lister == nil {
		e.Lister = &provider.RemoteLister{Auth: a}
	}

	if e.Dater == nil {
		e.Dater = &provider.RemoteDater{URL: url, Auth: a, Token: auth.GitHubToken()}
	}
}

// collectTagNames resolves a repository whose tags all carry a prefix or a date, such as
// "helm-chart-4.12.0" or "2026_06_11.a9c61ff", which match no default SemVer filter: its
// versions are read out of the names of listed, its tags. found is false when they carry
// none.
func (e *GitEngine) collectTagNames(
	ctx context.Context, listed []*provider.GitMetadata,
) (found bool, err error) {
	url, constraints := e.Config.Spec.GitRepository.URL, e.Config.Spec.Policy.SemVer.Constraints

	resolved, latest, err := resolveFromTagNames(listed, constraints)
	if err != nil {
		return false, fmt.Errorf("%s: %w", url, err)
	}

	if e.rule != nil {
		free, _, err := resolveFromTagNames(listed, e.unruled.SemVer.Constraints)
		if err != nil {
			return false, fmt.Errorf("%s: %w", url, err)
		}

		if e.ruleOut(resolved, free) {
			return true, nil
		}
	}

	if resolved == nil {
		return false, nil
	}

	klog.V(2).InfoS("resolved a version from tag names", "url", url,
		"tag", resolved.Data.Ref.Name().Short(), "version", resolved.SemVer.Original())

	e.Base.Status.Candidates = listed
	e.Base.Status.Resolved, e.Base.Status.Latest = resolved, latest

	return true, e.oldEnough(ctx, listed, func(c []*provider.GitMetadata) (
		*version.Version[*provider.GitMetadata], error,
	) {
		w, _, err := resolveFromTagNames(c, constraints)

		return w, err
	})
}

// heldByRule records what the repository's update rule, when it has one, holds its pins
// from among candidates, and reports whether it holds them where they are.
func (e *GitEngine) heldByRule(candidates []*provider.GitMetadata) (bool, error) {
	if e.rule == nil {
		return false, nil
	}

	pick := func(p *version.Policy) (*version.Version[*provider.GitMetadata], error) {
		v, _, err := policy.New(p, e.Base.NameFn).Apply(candidates, e.FilterRe)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Config.Spec.GitRepository.URL, err)
		}

		return v, nil
	}

	winner, err := pick(e.Config.Spec.Policy)
	if err != nil {
		return false, err
	}

	free, err := pick(e.unruled)
	if err != nil {
		return false, err
	}

	return e.ruleOut(winner, free), nil
}

// ruleOut records what the repository's update rule holds its pins from: free, which its
// default picks, where winner, which the rule allows, is older. It reports whether the
// pins are held where they are.
func (e *GitEngine) ruleOut(winner, free *version.Version[*provider.GitMetadata]) bool {
	if e.rule.Held {
		winner = nil
	}

	e.Base.RuleOut(winner, free)

	return e.Base.Status.Held
}

// collectPinned resolves the reference the Transformer pins by name among candidates, a
// branch held to the release-age floor.
func (e *GitEngine) collectPinned(ctx context.Context, candidates []*provider.GitMetadata) error {
	spec := e.Config.Spec.GitRepository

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
	if spec.Ref.Type == refTypeBranch {
		return e.branchBefore(ctx)
	}

	return nil
}

// oldEnough holds the resolved version to the release-age floor: it moves it to the
// newest candidate choose picks that was published by the cutoff, or holds the pins
// when none was.
func (e *GitEngine) oldEnough(
	ctx context.Context, candidates []*provider.GitMetadata,
	choose func([]*provider.GitMetadata) (*version.Version[*provider.GitMetadata], error),
) error {
	if e.Config.Spec.MutableTags {
		return nil // a tag its publisher moves on purpose keeps no older commit to wait on
	}

	released := func(ctx context.Context, m *provider.GitMetadata) (time.Time, error) {
		return e.Dater.Released(ctx, m.Ref)
	}
	winner, err := ktransform.OldEnough(
		ctx, e.Base, candidates, e.Base.Status.Resolved, choose, released)

	return e.settle(winner, err)
}

// branchBefore holds the pinned branch to the release-age floor: it moves the pin to the
// newest commit on it, along its first parents, committed by the cutoff, under the
// branch's name. Each commit it passes over is recorded as the floor passed over it, so a
// pin already at one keeps it.
func (e *GitEngine) branchBefore(ctx context.Context) error {
	cutoff, err := e.Base.Cutoff()
	if err != nil || cutoff.IsZero() {
		return err
	}

	head := e.Base.Status.Resolved

	ref, passed, err := e.Dater.Before(ctx, head.Data.Ref, cutoff)
	// The first version recorded is reported as the newest, which is the head.
	newest := head.Data.Ref.Hash().String()
	if at, ok := passed[newest]; ok {
		e.Base.Pass(newest, at)
	}

	for hash, at := range passed {
		e.Base.Pass(hash, at)
	}

	if errors.Is(err, ktransform.ErrNoneOldEnough) {
		// The held report dates the newest version by its name.
		e.Base.Pass(head.Value, passed[newest])
	}

	var winner *version.Version[*provider.GitMetadata]
	if err == nil {
		winner = &version.Version[*provider.GitMetadata]{
			Value: head.Value, SemVer: head.SemVer, Data: &provider.GitMetadata{Ref: ref},
		}
	}

	return e.settle(winner, err)
}

// settle records the floor's winner as the resolved version, or holds the pins when
// err is ktransform.ErrNoneOldEnough.
func (e *GitEngine) settle(winner *version.Version[*provider.GitMetadata], err error) error {
	switch {
	case errors.Is(err, ktransform.ErrNoneOldEnough):
		e.Base.Status.Resolved, e.Base.Status.Held = nil, true

		return nil
	case err != nil:
		return fmt.Errorf("%s: %w", e.Config.Spec.GitRepository.URL, err)
	}

	e.Base.Status.Resolved = winner

	return nil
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

// taggedCommits returns whether one of a tag pin's refs, its tags listed with
// their commits peeled, names a commit, by its object ID or an abbreviation of
// it. Only the most specific tags count: those that end in a full version, when
// the repository has any. A floating tag such as v4, which shares its commit
// with v4.2.2, would otherwise still name the commit after v4.2.2 moved off it.
// A value that is not an object ID, or is Git's null object ID, is a
// placeholder: it names no commit for a tag to have left. A branch or commit
// pin's refs are not all tags, so it returns nil for those.
func taggedCommits(refType string, tags []*plumbing.Reference) func(string) bool {
	if refType == refTypeBranch || refType == refTypeCommit {
		return nil
	}

	var commits, full []string
	for _, t := range tags {
		commits = append(commits, t.Hash().String())
		if fullVersion.MatchString(t.Name().Short()) {
			full = append(full, t.Hash().String())
		}
	}

	if len(full) > 0 {
		commits = full
	}

	return func(commit string) bool {
		if !objectID.MatchString(commit) || strings.Trim(commit, "0") == "" {
			return true
		}

		return slices.ContainsFunc(commits, func(c string) bool {
			return strings.HasPrefix(c, commit)
		})
	}
}

// fullVersion matches a tag that ends in a full version, major, minor and
// patch, as v4.2.2, helm-chart-4.12.0 and v1.2.3-rc.1 do and v4 does not.
var fullVersion = regexp.MustCompile(`\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]*)?$`)

// objectID matches a commit's object ID, whole or abbreviated as Git allows.
var objectID = regexp.MustCompile(`^[0-9a-f]{4,64}$`)
