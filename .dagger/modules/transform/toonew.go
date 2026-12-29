// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"

	"dagger/transform/updates"
)

// tooNew returns what says why pins of source wait to move to an image at now: the build
// date the image states is after the release-age floor's cutoff of one of them, or it
// states none that can be true.
func (t *Transform) tooNew(
	ctx context.Context, source tree.Tree, now time.Time,
) (func(ctx context.Context, of []marker.Pin, image string) (string, error), error) {
	cutoffOf, err := updates.Cutoffs(ctx, source, now, t.ReleaseAgeDays,
		func(days int) (time.Time, error) { return cutoff(now, days) })
	if err != nil {
		return nil, err
	}

	built := pinsapply.BuildDates()

	return func(ctx context.Context, of []marker.Pin, image string) (string, error) {
		at, err := built(ctx, image)
		if err != nil {
			return "", err
		}

		// Pins of one package move together, so the one that waits longest decides.
		before := cutoffOf(&of[0])
		for i := range of[1:] {
			if next := cutoffOf(&of[i+1]); next.Before(before) {
				before = next
			}
		}

		switch {
		case at.IsZero():
			return "its image states no known build date", nil
		case !at.After(before):
			return "", nil
		}

		return fmt.Sprintf("its image states that it was built %s, and the release-age floor "+
			"wants %s or earlier", at.UTC().Format(time.RFC3339), before.Format(time.RFC3339)), nil
	}, nil
}
