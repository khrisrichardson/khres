// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package cutoff says by when a release must have been published for a Go module's
// requirement to move to it, as the workspace's update policy states: a compromised release
// is usually found and pulled within days, so nothing moves to one that is too new.
package cutoff

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"
)

// Of returns by when a release must have been published for a run at now to
// move a requirement of source to it, as RFC 3339: floored, by the age source's update
// policy states for the workspace, and of each requirement that a rule of it states another
// for, a line of ruled: its go.mod's directory, its module path and its own.
func Of(
	ctx context.Context, source tree.Tree, now time.Time,
) (floored string, ruled []string, err error) {
	stated, err := policy.Stated(ctx, source)
	if err != nil {
		return "", nil, err
	}

	at, err := policy.Cutoff(now, stated.ReleaseAgeDays())
	if err != nil {
		return "", nil, err
	}

	required, err := requirements.Read(ctx, source)
	if err != nil {
		return "", nil, err
	}

	rules := stated.On(now)

	for i := range required {
		update := rules.For(&required[i].Pin)
		if update.ReleaseAgeDays == nil {
			continue
		}

		own, err := policy.Cutoff(now, *update.ReleaseAgeDays)
		if err != nil {
			return "", nil, err
		}

		ruled = append(ruled, strings.Join([]string{
			path.Dir(required[i].File), required[i].Module, own.Format(time.RFC3339),
		}, " "))
	}

	return at.Format(time.RFC3339), ruled, nil
}
