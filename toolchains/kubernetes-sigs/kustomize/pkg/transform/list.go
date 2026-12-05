// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"fmt"
	"regexp"

	"github.com/Masterminds/semver/v3"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version/policy"
)

// ListEngine resolves the version of a source whose versions can be listed: it
// lists them, filters them, caps them, and takes the winner by the configured
// policy or, without one, the source's own default pick. Every transformer whose
// source is a list of versions, a registry or an index, is one.
type ListEngine[M any] struct {
	// Base writes the winner into the resources it targets.
	Base *BaseEngine[M]
	// Name names the source in errors: the Transformer's name.
	Name string
	// Filter and Policy are the Transformer's.
	Filter *version.Filter
	Policy *version.Policy
	// FilterRe is the compiled filter expression, nil when the filter has none.
	FilterRe *regexp.Regexp
	// Defaults fills in the Transformer's unset fields.
	Defaults func() error
	// List lists the source's versions; tests may replace it.
	List func(ctx context.Context) ([]M, error)
	// Cap, when set, drops the candidates above a ceiling, such as the version a
	// Git Transformer resolves. A ceiling it cannot find fails the run: dropping
	// the cap would let the pin move past what it was meant to follow.
	Cap func(ctx context.Context, candidates []M) ([]M, error)
	// Pick, when set, is the pick without a policy, as the source's own client
	// would choose: winner, and newest to report when it is not the winner. Without
	// it, the default SemVer policy picks.
	Pick func(candidates []M) (winner, newest M, ok bool)
	// Resolved, when set, runs on the winner before it is written, as for a value
	// that needs more than the listing, such as an image's digest.
	Resolved func(ctx context.Context, winner M) error

	// filterErr records an invalid filter expression, which CollectData reports.
	filterErr error
}

// NewListEngine returns an engine for base's source, with the Transformer's
// filter and policy.
func NewListEngine[M any](
	name string, base *BaseEngine[M], filter *version.Filter, pol *version.Policy,
) *ListEngine[M] {
	e := &ListEngine[M]{Base: base, Name: name, Filter: filter, Policy: pol}
	if filter != nil && filter.RegExp != nil && filter.RegExp.Expr != "" {
		re, err := regexp.Compile(filter.RegExp.Expr)
		if err != nil {
			e.filterErr = fmt.Errorf("invalid filter regexp %q: %w", filter.RegExp.Expr, err)
		}
		e.FilterRe = re
	}
	return e
}

// Default implements core.DataCollector.
func (e *ListEngine[M]) Default() error {
	if e.Defaults == nil {
		return nil
	}
	return e.Defaults()
}

// CollectData implements core.DataCollector. A source that cannot be listed, or
// whose versions select no winner, fails, since skipping it would leave its pins
// looking current.
func (e *ListEngine[M]) CollectData(ctx context.Context) error {
	if e.filterErr != nil {
		return fmt.Errorf("%s: %w", e.Name, e.filterErr)
	}
	candidates, err := e.List(ctx)
	if err != nil {
		return fmt.Errorf("%s: list versions: %w", e.Name, err)
	}
	candidates = FilterCandidates(candidates, e.Base.NameFn, e.Filter, e.FilterRe)
	if e.Cap != nil {
		if candidates, err = e.Cap(ctx, candidates); err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
	}
	e.Base.Status.Candidates = candidates

	switch selector := policy.New(e.Policy, e.Base.NameFn); {
	case selector != nil:
		winner, latest, err := selector.Apply(candidates, e.FilterRe)
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
		e.Base.Status.Resolved, e.Base.Status.Latest = winner, latest
	case e.Pick != nil:
		if winner, newest, ok := e.Pick(candidates); ok {
			e.Base.Status.Resolved = e.versionOf(winner)
			e.Base.Status.Latest = e.versionOf(newest)
		}
	default:
		if err := e.Base.Resolve(e.FilterRe); err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
	}

	// Nothing resolved leaves the pin as it is, looking current while it goes stale,
	// so it fails the run, as an unreadable source does.
	if e.Base.Status.Resolved == nil {
		return fmt.Errorf("%s: no version of %d candidates is selectable", e.Name, len(candidates))
	}
	if e.Resolved != nil {
		if err := e.Resolved(ctx, e.Base.Status.Resolved.Data); err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
	}
	return nil
}

// versionOf returns m as a selected version, with its SemVer parts for the setters
// when its name is a SemVer version.
func (e *ListEngine[M]) versionOf(m M) *version.Version[M] {
	name := e.Base.NameFn(m)
	v := &version.Version[M]{Value: name, Data: m}
	if sv, err := semver.NewVersion(name); err == nil {
		v.SemVer = sv
	}
	return v
}

// Apply implements Engine.
func (e *ListEngine[M]) Apply(items []*yaml.RNode) error {
	if err := e.Base.Process(items, e.FilterRe); err != nil {
		// A setter left unwritten would read as current, so it fails the run.
		return fmt.Errorf("apply setters for %s: %w", e.Name, err)
	}
	return nil
}

// Results implements Engine.
func (e *ListEngine[M]) Results() []*framework.Result {
	return e.Base.Results()
}

// Target implements Engine.
func (e *ListEngine[M]) Target(path string) {
	e.Base.Selectors = append(e.Base.Selectors, krm.TargetSelector{Path: path})
}

// BelowCeiling returns the candidates whose names are SemVer versions no higher than
// ceiling, and those whose names are not SemVer versions; with no ceiling, all of
// them.
func BelowCeiling[M any](candidates []M, ceiling *semver.Version, name func(M) string) []M {
	if ceiling == nil {
		return candidates
	}
	kept := make([]M, 0, len(candidates))
	for _, m := range candidates {
		if sv, err := semver.NewVersion(name(m)); err == nil && sv.GreaterThan(ceiling) {
			continue
		}
		kept = append(kept, m)
	}
	return kept
}

// StableOrNewest returns the highest stable candidate or, with none stable, the newest,
// as a package manager's install command chooses, and the newest candidate, pre-releases
// included, to report when it is not the winner. A candidate is stable when its name is a
// SemVer version with no pre-release part and stable, when set, also accepts it; one
// whose name is not SemVer is passed over. ok is false when none is SemVer.
func StableOrNewest[M comparable](
	candidates []M, name func(M) string, stable func(M) bool,
) (winner, newest M, ok bool) {
	var best M
	var bestV, newestV *semver.Version
	for _, m := range candidates {
		sv, err := semver.NewVersion(name(m))
		if err != nil {
			continue
		}
		if newestV == nil || sv.GreaterThan(newestV) {
			newest, newestV = m, sv
		}
		if sv.Prerelease() == "" && (stable == nil || stable(m)) &&
			(bestV == nil || sv.GreaterThan(bestV)) {
			best, bestV = m, sv
		}
	}
	if bestV != nil {
		return best, newest, true
	}
	return newest, newest, newestV != nil
}
