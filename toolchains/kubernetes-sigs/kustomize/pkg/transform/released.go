// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// ReleasedBeforeEnv names the environment variable that holds the release-age
// floor's cutoff, as an RFC 3339 time: a pin moves only to a release published
// by then. Unset, every release qualifies.
const ReleasedBeforeEnv = "KHRES_RELEASED_BEFORE"

// releasedBefore returns the cutoff ReleasedBeforeEnv holds, the zero time when
// it is unset. It is read once a process.
var releasedBefore = sync.OnceValues(func() (time.Time, error) {
	v := os.Getenv(ReleasedBeforeEnv)
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: %w", ReleasedBeforeEnv, err)
	}
	return t, nil
})

// errNoneOldEnough is what oldEnough returns when every selectable candidate
// was released after the cutoff.
var errNoneOldEnough = errors.New("every selectable version was published after the cutoff")

// oldEnough returns winner when it was released by the cutoff and, when it was
// not, the candidate choose would pick next, until one was; errNoneOldEnough
// when none was. Each release after the cutoff that it passes over is recorded
// in Base.Young, so a pin already at one keeps it. A candidate whose release time is unknown,
// the zero time, qualifies: its source cannot say how new it is.
func (e *ListEngine[M]) oldEnough(
	ctx context.Context, candidates []M, winner *version.Version[M],
) (*version.Version[M], error) {
	if e.Released == nil || winner == nil {
		return winner, nil
	}
	cutoff, err := releasedBefore()
	if err != nil || cutoff.IsZero() {
		return winner, err
	}
	for winner != nil {
		released, err := e.Released(ctx, winner.Data)
		if err != nil {
			return nil, fmt.Errorf("release time of %s: %w", winner.Value, err)
		}
		if !released.After(cutoff) {
			return winner, nil
		}
		if e.Base.Young == nil {
			e.Base.Young = map[string]time.Time{}
		}
		e.Base.Young[winner.Value] = released
		name := winner.Value
		candidates = slices.DeleteFunc(slices.Clone(candidates), func(m M) bool {
			return e.Base.NameFn(m) == name
		})
		if len(candidates) == 0 {
			return nil, errNoneOldEnough
		}
		if winner, _, err = e.choose(candidates); err != nil {
			return nil, err
		}
	}
	return nil, errNoneOldEnough
}
