// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/Masterminds/semver/v3"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version/policy"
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
	// List lists the source's versions; tests may replace it. Its error is a
	// version.WithdrawnError when the source has versions and its publisher withdrew
	// them all.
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
	// Released, when set, returns when a candidate was published, the zero time
	// when its source cannot say, which waits. With it, the winner is the one among the
	// candidates published by the release-age floor's cutoff: see
	// ReleasedBeforeEnv. It is asked only of the candidates the pick reaches, so
	// it may read the network.
	Released func(ctx context.Context, candidate M) (time.Time, error)
	// Vulnerable, when set, returns the IDs of the known vulnerabilities of each
	// of versions, by version, leaving out those with none. With it, a winner the
	// release-age floor picked that has a vulnerability a younger version fixes
	// moves past the floor to the oldest version that fixes it.
	Vulnerable func(ctx context.Context, versions []string) (map[string][]string, error)

	// OwnOrder is true for a source whose versions have an order SemVer does not
	// follow, so no range can hold them.
	OwnOrder bool

	// rule is the source's update rule, nil when it has none, and unruled the policy
	// the source has without it.
	rule    *UpdateRule
	unruled *version.Policy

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
// looking current. One with no selectable version known to have been published by
// the release-age floor's cutoff is held, and so is one whose publisher withdrew every
// version: its pins stay as they are.
func (e *ListEngine[M]) CollectData(ctx context.Context) error {
	if e.filterErr != nil {
		return fmt.Errorf("%s: %w", e.Name, e.filterErr)
	}

	candidates, err := e.List(ctx)
	if withdrawn, ok := errors.AsType[*version.WithdrawnError](err); ok {
		e.Base.withdrawn, e.Base.Status.Held = withdrawn.Detail, true

		return nil
	}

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

	winner, latest, err := e.allowed(candidates)
	if err != nil {
		return fmt.Errorf("%s: %w", e.Name, err)
	}

	if e.Base.Status.Held {
		return nil
	}
	// Nothing resolved leaves the pin as it is, looking current while it goes stale,
	// so it fails the run, as an unreadable source does.
	if winner == nil {
		return fmt.Errorf("%s: no version of %d candidates is selectable", e.Name, len(candidates))
	}

	e.Base.Status.Latest = latest
	switch winner, err = e.oldEnough(ctx, candidates, winner); {
	case errors.Is(err, ErrNoneOldEnough):
		e.Base.Status.Held = true

		return nil
	case err != nil:
		return fmt.Errorf("%s: %w", e.Name, err)
	}

	e.Base.Status.Resolved = winner
	if e.Resolved != nil {
		if err := e.Resolved(ctx, e.Base.Status.Resolved.Data); err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
	}

	return nil
}

// allowed is choose under the source's update rule, when it has one: it also records
// what that holds the pins from, and holds them when it allows nothing.
func (e *ListEngine[M]) allowed(
	candidates []M,
) (winner, latest *version.Version[M], err error) {
	if e.rule == nil {
		return e.choose(candidates)
	}

	free, latest, err := e.chooseBy(e.unruled, candidates)
	if err != nil {
		return nil, nil, err
	}

	if !e.rule.Held {
		if winner, latest, err = e.choose(candidates); err != nil {
			return nil, nil, err
		}
	}

	e.Base.RuleOut(winner, free)

	return winner, latest, nil
}

// choose is chooseBy for e's own policy.
func (e *ListEngine[M]) choose(candidates []M) (winner, latest *version.Version[M], err error) {
	return e.chooseBy(e.Policy, candidates)
}

// chooseBy returns the winner among candidates, by pol or, without one, the source's
// own pick or the default policy, and the newest of them; a nil winner when none is
// selectable.
func (e *ListEngine[M]) chooseBy(
	pol *version.Policy, candidates []M,
) (winner, latest *version.Version[M], err error) {
	switch selector := policy.New(pol, e.Base.NameFn); {
	case selector != nil:
		return selector.Apply(candidates, e.FilterRe)
	case e.Pick != nil:
		if w, newest, ok := e.Pick(candidates); ok {
			return e.versionOf(w), e.versionOf(newest), nil
		}

		return nil, nil, nil
	case e.Base.SelectionPolicy == nil:
		return nil, nil, fmt.Errorf("%s: no selection policy", e.Name)
	case len(candidates) == 0:
		return nil, nil, fmt.Errorf("%s: no candidate versions", e.Name)
	default:
		return e.Base.SelectionPolicy.Apply(candidates, e.FilterRe)
	}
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
	var (
		best           M
		bestV, newestV *semver.Version
	)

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
