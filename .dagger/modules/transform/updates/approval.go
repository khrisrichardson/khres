// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// Approval returns what says why source's update policy has pins of one package wait for
// someone's approval at now, or nothing when it does not, as pkg/pins/apply asks it. A rule that
// says so holds a pin with a Transformer of its own too, and one written from a file,
// since neither says who moves it.
func Approval(
	ctx context.Context, source tree.Tree, now time.Time,
) (func(of []marker.Pin) (why string), error) {
	p, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	p = p.On(now)

	return func(of []marker.Pin) string {
		for i := range of {
			if why := p.For(&of[i]).Approval; why != "" {
				return fmt.Sprintf("%s leaves it for someone to approve: %s", File, why)
			}
		}

		return ""
	}, nil
}
