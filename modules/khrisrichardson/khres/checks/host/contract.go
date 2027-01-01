// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package host

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// TestGenerator fails unless g, on files its author planted, with runner running its
// tools, holds to each rule a reconcile rests on:
//   - it runs, given no file but those its Files name, and changes only what they say it
//     writes;
//   - it makes the same change to the same files each time;
//   - on its own output it changes nothing, or its stale check fails right after the
//     reconcile that ran it.
//
// It fails too when g changes nothing in files, which shows none of these. It is for
// the author of a generator, as testing/fstest.TestFS is for the author of a file
// system. A generator that needs Dagger can't be judged by it.
func TestGenerator(
	ctx context.Context, files fs.FS, runner command.Runner, g *checks.Generator,
) error {
	first, changed, err := changeOf(ctx, files, runner, g)
	if err != nil {
		return fmt.Errorf("%s could not run: %w", g.Name, err)
	}

	if len(changed) == 0 {
		return fmt.Errorf("%s changes nothing in these files: plant one it changes", g.Name)
	}

	const times = 5
	for range times {
		if differs := again(ctx, files, runner, g, first); differs != nil {
			return differs
		}
	}

	_, changed, err = changeOf(ctx, first.To, runner, g)
	if err != nil {
		return fmt.Errorf("%s could not run on its own output: %w", g.Name, err)
	}

	if len(changed) > 0 {
		return fmt.Errorf("%s changes its own output when it runs again: %q", g.Name, changed)
	}

	return nil
}

// again fails unless g makes of files what it made of them first.
func again(
	ctx context.Context, files fs.FS, runner command.Runner, g *checks.Generator, first tree.Diff,
) error {
	second, _, err := changeOf(ctx, files, runner, g)
	if err != nil {
		return fmt.Errorf("%s could not run again on the same files: %w", g.Name, err)
	}

	differ, err := tree.Diff{From: first.To, To: second.To}.Changed(ctx, nil, nil)
	if err != nil {
		return fmt.Errorf("compare two runs of %s: %w", g.Name, err)
	}

	if len(differ) > 0 {
		return fmt.Errorf("%s writes something else to the same files each time: %q", g.Name, differ)
	}

	return nil
}
