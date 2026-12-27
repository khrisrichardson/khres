// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// ReleasedBeforeEnv names the environment variable that holds the release-age
// floor's cutoff, as an RFC 3339 time: a pin moves only to a release published
// by then. Unset, every release qualifies.
const ReleasedBeforeEnv = "KHRES_RELEASED_BEFORE"

// releasedBefore returns the cutoff ReleasedBeforeEnv holds, the zero time when
// it is unset.
var releasedBefore = func() (time.Time, error) {
	v := os.Getenv(ReleasedBeforeEnv)
	if v == "" {
		return time.Time{}, nil
	}

	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: %w", ReleasedBeforeEnv, err)
	}

	return t, nil
}

// ErrNoneOldEnough is what OldEnough returns when no selectable candidate is known
// to have been published by the cutoff.
var ErrNoneOldEnough = errors.New(
	"no selectable version is known to have been published by the cutoff")

// ReleasedBefore returns the release-age floor's cutoff, the zero time when it is
// unset, as ReleasedBeforeEnv holds it.
func ReleasedBefore() (time.Time, error) { return releasedBefore() }

// Cutoff returns the release-age floor's cutoff for e's source, the zero time when it
// has none.
func (e *BaseEngine[T]) Cutoff() (time.Time, error) {
	if e.ReleasedBefore != nil {
		return *e.ReleasedBefore, nil
	}

	return ReleasedBefore()
}

// PublishedBy reports whether a version whose publication time is published was out by
// cutoff. One with no known date was not: nothing says how new it is.
func PublishedBy(published, cutoff time.Time) bool {
	return !undated(published) && !published.After(cutoff)
}

// undated reports whether at is no date: the zero time, or the start of Unix time,
// which a source that counts in it gives for none.
func undated(at time.Time) bool { return at.Unix() <= 0 }

// publishedOn says in words when a version was published, which at is.
func publishedOn(at time.Time) string {
	if undated(at) {
		return "has no known publication date"
	}

	return "was published " + at.UTC().Format(time.DateOnly)
}

// oldEnough is OldEnough for e, with its pick and its Released, and then, when
// the winner is vulnerable, pastFloor.
func (e *ListEngine[M]) oldEnough(
	ctx context.Context, candidates []M, winner *version.Version[M],
) (*version.Version[M], error) {
	if e.Released == nil {
		return winner, nil
	}

	cutoff, err := e.Base.Cutoff()
	if err != nil {
		return nil, err
	}

	choose := func(c []M) (*version.Version[M], error) {
		w, _, chooseErr := e.choose(c)

		return w, chooseErr
	}
	// The candidates OldEnough passes over, newest first, as its pick ranks them.
	var young []M

	released := func(ctx context.Context, m M) (time.Time, error) {
		at, releasedErr := e.Released(ctx, m)
		if releasedErr == nil && !cutoff.IsZero() && !PublishedBy(at, cutoff) {
			young = append(young, m)
		}

		return at, releasedErr
	}
	if winner, err = OldEnough(ctx, e.Base, candidates, winner, choose, released); err != nil {
		return nil, err
	}

	if e.Vulnerable == nil || len(young) == 0 {
		return winner, nil
	}

	return e.pastFloor(ctx, winner, young)
}

// pastFloor returns the oldest of young, the candidates the floor passed over,
// newest first, when winner has a known vulnerability that the newest of them
// does not, and that one has none the newest does not; otherwise winner. A
// vulnerability the newest release still has is one no move clears, so it
// neither starts a move nor stops one.
func (e *ListEngine[M]) pastFloor(
	ctx context.Context, winner *version.Version[M], young []M,
) (*version.Version[M], error) {
	names := make([]string, 0, len(young)+1)
	for _, m := range young {
		names = append(names, e.Base.NameFn(m))
	}

	pick := e.Base.NameFn(winner.Data)

	known, err := e.Vulnerable(ctx, append(names, pick))
	if err != nil {
		return nil, fmt.Errorf("known vulnerabilities: %w", err)
	}

	fixedBy := func(name string) []string {
		return slices.DeleteFunc(slices.Clone(known[name]), func(id string) bool {
			return slices.Contains(known[names[0]], id)
		})
	}

	fixes := fixedBy(pick)
	if len(fixes) == 0 {
		return winner, nil
	}

	for i, y := range slices.Backward(young) {
		if len(fixedBy(names[i])) > 0 {
			continue
		}

		e.Base.RecordResult(fmt.Sprintf("[%s] %s skips the release-age floor: %s, the newest "+
			"version published by its cutoff, has %s, which %s fixes", e.Base.Name, names[i], pick,
			strings.Join(fixes, ", "), names[i]), framework.Warning, nil)
		e.Base.Why = Reason{Kind: ReasonVulnerability, Detail: fmt.Sprintf("%s has %s, which %s fixes",
			pick, strings.Join(fixes, ", "), names[i])}
		// A target pinned at it, or at an older one the floor passed over, moves too.
		for _, name := range names[i:] {
			delete(e.Base.Young, name)
		}

		return e.versionOf(y), nil
	}

	return winner, nil
}

// OldEnough returns winner when released says it was published by the cutoff and,
// when it was not, the candidate choose picks next, until one was;
// ErrNoneOldEnough when none was. Each candidate it passes over is recorded in
// base.Young, so a pin already at one keeps it. One whose publication time is
// unknown is passed over too: its source cannot say how new it is. Without a cutoff
// it returns winner.
func OldEnough[M any](
	ctx context.Context, base *BaseEngine[M], candidates []M, winner *version.Version[M],
	choose func([]M) (*version.Version[M], error),
	released func(context.Context, M) (time.Time, error),
) (*version.Version[M], error) {
	if winner == nil {
		return nil, nil //nolint:nilnil // no winner to hold to the floor: the caller's to report
	}

	cutoff, err := base.Cutoff()
	if err != nil || cutoff.IsZero() {
		return winner, err
	}

	for winner != nil {
		at, err := released(ctx, winner.Data)
		if err != nil {
			return nil, fmt.Errorf("release time of %s: %w", winner.Value, err)
		}

		if PublishedBy(at, cutoff) {
			return winner, nil
		}

		base.Pass(winner.Value, at)
		// By the candidate's own name: a winner's value may be what its setters write,
		// such as the version a prefixed tag carries.
		name := base.NameFn(winner.Data)

		candidates = slices.DeleteFunc(slices.Clone(candidates), func(m M) bool {
			return base.NameFn(m) == name
		})
		if len(candidates) == 0 {
			return nil, ErrNoneOldEnough
		}

		if winner, err = choose(candidates); err != nil {
			return nil, err
		}
	}

	return nil, ErrNoneOldEnough
}

// Pass records that the release-age floor passed over the version named name,
// published at at, or at no known time, so a target already pinned at it keeps it.
// The first it passes over is the newest, which the pins' Reason names.
func (e *BaseEngine[T]) Pass(name string, at time.Time) {
	if e.Young == nil {
		e.Young = map[string]time.Time{}
	}

	if e.Why.Kind == "" {
		e.Why = Reason{Kind: ReasonFloor, Detail: name + ", the newest, " + publishedOn(at)}
	}

	if e.newest == "" {
		e.newest, e.newestAt = name, at
	}

	e.Young[name] = at
}
