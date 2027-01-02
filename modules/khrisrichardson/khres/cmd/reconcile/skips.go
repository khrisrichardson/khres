// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/reconcile/internal/dagger"
	"dagger/reconcile/skips"
)

// skipsFiles is what Skips reads.
var skipsFiles = skips.Files

// Skips fails when dagger.toml skips a function that would run, or runs a check it shouldn't.
//
// A workspace skips a check or a generator that has nothing to examine, since
// one whose Discoveries find nothing is refused rather than run to pass. The
// skip stays declared by hand, but nothing else notices when its reason goes:
// add a cluster template, and the skip goes on suppressing a check that now
// has something to examine. So each function a skip names, or check of a
// collection's items, such as modules/lint, is held to its reason: when every
// Discovery it reads finds something, and its collection holds an item, it would
// run, and Skips fails naming the skip and what each finds. A function that reads
// no Discovery and no collection is skipped for some other reason, which this
// cannot judge, and any other path below a function, such as a generator's stale
// check, skips the check and not what it examines.
//
// A generator that follows the network, as its declaration says, writes something new once the
// network has it, so its stale check fails on a day when nothing here changed. Skips fails unless
// dagger.toml skips that check. Its receipt examines dagger.toml, and finds there each skip whose
// function would now run, and each such generator.
// +check
func (*Reconcile) Skips(ctx context.Context, ws *dagger.Workspace) error {
	workspace := skipsFiles.Workspace(ws)
	source := treedirectory.Tree{Directory: skipsFiles.Source(ws)}

	return keep(ctx, skips.Check.Name, func(run *sarif.Run) error {
		skipped, err := skip.Skipped(ctx, workspace)
		if err != nil {
			return err
		}

		generators, err := directory.Generators(ctx, skipsFiles.Source(ws), skipsFiles.Artifacts(ws))
		if err != nil {
			return err
		}

		judgment, err := skips.Judge(ctx, source, directory.Fetch, skipped, generators)
		if err != nil {
			return err
		}

		judgment.Record(run)

		return nil
	})
}
