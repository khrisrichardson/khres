// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/reconcile/internal/dagger"
	"dagger/reconcile/skips"
)

// skipsFiles is what Skips reads: every file, since what a skipped function's
// Discoveries find may be any, and the modules, whose functions the skips
// name and whose declarations say what each reads.
var skipsFiles = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Skips fails when a function dagger.toml skips would now run.
//
// A workspace skips a check or a generator that has nothing to examine, since
// one whose Discoveries find nothing is refused rather than run to pass. The
// skip stays declared by hand, but nothing else notices when its reason goes:
// add a cluster template, and the skip goes on suppressing a check that now
// has something to examine. So each function a skip names whole is held to
// its reason: when every Discovery it reads finds something, it would run,
// and Skips fails naming the skip and what each finds. A function that reads
// no Discovery is skipped for some other reason, which this cannot judge, and
// a path below a function, such as a generator's stale check, skips the check
// and not what it examines. Its receipt examines dagger.toml, and finds each
// skip whose function would now run, at dagger.toml.
// +check
func (*Reconcile) Skips(ctx context.Context, ws *dagger.Workspace) error {
	workspace := skipsFiles.Workspace(ws)
	source := treedirectory.Tree{Directory: skipsFiles.Source(ws)}

	return keep(ctx, "reconcile skips", func(run *sarif.Run) error {
		skipped, err := skip.Skipped(ctx, workspace)
		if err != nil {
			return err
		}

		stale, err := skips.Stale(ctx, source, directory.Fetch, skipped)
		if err != nil {
			return err
		}

		found := make([]finding, 0, len(stale))
		for _, message := range stale {
			found = append(found, finding{declaration.Config, "skip-would-run", message})
		}

		outcome.Reported(run, outcome.KindFile, declaration.Config)
		judge(run, found)

		return nil
	})
}
