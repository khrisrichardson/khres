// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// everyGenerator is why a reconcile that starts from no change has the SDK code
// of every module written.
const everyGenerator = "every generator runs"

// since is what changed the workspace since what a reconcile compares it with:
// the change it starts from, and each its generators made, of type C. A run of
// an SDK's generator writes the code of the modules these reach, found again
// for each run, since a file another generator wrote may reach more.
type since[C any] struct {
	// every is set for a reconcile of everything, which starts from no change.
	every   bool
	changes []C
}

// sinceStart returns the changes of a reconcile that has run nothing: start, or
// none with opts.All, which ignores it.
func sinceStart[C any](start C, opts reconcile.Options) since[C] {
	if opts.All {
		return since[C]{every: true}
	}

	return since[C]{changes: []C{start}}
}

// add adds c, a change a generator made.
func (s *since[C]) add(c C) { s.changes = append(s.changes, c) }

// reach returns the modules of source whose SDK code the generator name writes
// again for the changes so far, whose paths changed gives, and false for the
// generator of no SDK.
func (s *since[C]) reach(
	ctx context.Context, source tree.Tree, name string,
	changed func(context.Context, C) ([]string, error),
) (declarations.Reach, bool, error) {
	if s.every {
		return declarations.EveryModule(ctx, source, name, everyGenerator)
	}

	var all []string

	for _, c := range s.changes {
		paths, err := changed(ctx, c)
		if err != nil {
			return declarations.Reach{}, false, fmt.Errorf("list what changed: %w", err)
		}

		all = append(all, paths...)
	}

	return declarations.Reached(ctx, source, name, all)
}
