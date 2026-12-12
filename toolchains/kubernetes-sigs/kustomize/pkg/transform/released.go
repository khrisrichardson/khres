// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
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

// ErrNoneOldEnough is what OldEnough returns when every selectable candidate was
// published after the cutoff.
var ErrNoneOldEnough = errors.New("every selectable version was published after the cutoff")

// ReleasedBefore returns the release-age floor's cutoff, the zero time when it is
// unset, as ReleasedBeforeEnv holds it.
func ReleasedBefore() (time.Time, error) { return releasedBefore() }

// oldEnough is OldEnough for e, with its pick and its Released.
func (e *ListEngine[M]) oldEnough(
	ctx context.Context, candidates []M, winner *version.Version[M],
) (*version.Version[M], error) {
	if e.Released == nil {
		return winner, nil
	}
	choose := func(c []M) (*version.Version[M], error) {
		w, _, err := e.choose(c)
		return w, err
	}
	return OldEnough(ctx, e.Base, candidates, winner, choose, e.Released)
}

// OldEnough returns winner when released says it was published by the cutoff and,
// when it was not, the candidate choose picks next, until one was;
// ErrNoneOldEnough when none was. Each candidate published after the cutoff that it
// passes over is recorded in base.Young, so a pin already at one keeps it. A
// candidate whose publication time is unknown, the zero time, qualifies: its
// source cannot say how new it is. Without a cutoff it returns winner.
func OldEnough[M any](
	ctx context.Context, base *BaseEngine[M], candidates []M, winner *version.Version[M],
	choose func([]M) (*version.Version[M], error),
	released func(context.Context, M) (time.Time, error),
) (*version.Version[M], error) {
	if winner == nil {
		return nil, nil //nolint:nilnil // no winner to hold to the floor: the caller's to report
	}
	cutoff, err := releasedBefore()
	if err != nil || cutoff.IsZero() {
		return winner, err
	}
	for winner != nil {
		at, err := released(ctx, winner.Data)
		if err != nil {
			return nil, fmt.Errorf("release time of %s: %w", winner.Value, err)
		}
		if !at.After(cutoff) {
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
// published at at, so a target already pinned at it keeps it.
func (e *BaseEngine[T]) Pass(name string, at time.Time) {
	if e.Young == nil {
		e.Young = map[string]time.Time{}
	}
	e.Young[name] = at
}
