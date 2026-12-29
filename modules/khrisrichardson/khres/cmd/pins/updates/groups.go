// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// Groups returns what names the group that source's update policy has pins of one package
// move with at now, and whether the pins of each group are to be at one version, by its
// name, as pkg/pins/apply asks them: those of one are, and those of several need not be. It
// fails for a name of these that no rule gives a group, on any day, and for one in both.
func Groups(
	ctx context.Context, source tree.Tree, now time.Time, one, several []string,
) (group func(of []marker.Pin) string, oneVersion map[string]bool, err error) {
	p, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	var wrong []error

	stated := p.Groups()
	oneVersion = map[string]bool{}

	for _, name := range slices.Concat(one, several) {
		if !slices.Contains(stated, name) {
			wrong = append(wrong, fmt.Errorf("no rule of %s has the groupName %q", File, name))
		}

		oneVersion[name] = slices.Contains(one, name)
		if oneVersion[name] && slices.Contains(several, name) {
			wrong = append(wrong, fmt.Errorf("group %q is to be at one version, and need not be", name))
		}
	}

	if err := errors.Join(wrong...); err != nil {
		return nil, nil, err
	}

	p = p.On(now)

	return func(of []marker.Pin) string {
		for i := range of {
			if name := p.For(&of[i]).Group; name != "" {
				return name
			}
		}

		return ""
	}, oneVersion, nil
}
