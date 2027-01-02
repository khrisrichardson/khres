// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/reconcile/internal/dagger"
	"dagger/reconcile/marks"
)

// marksFiles is what Marks reads.
var marksFiles = marks.Files

// Marks fails when a file is marked generated and no generator writes it.
//
// The checks of hand-written files, such as the lint of shell scripts and Markdown, and the
// formatters leave out a file that a .gitattributes marks linguist-generated or
// gitlab-generated, since the stale check of its generator judges it. A forge folds its diff
// too. So a mark on a file that no generator writes takes the file out of every check, and
// out of a reviewer's sight. This fails on each such file. A generator that writes only a part
// of one, such as a value of a YAML file, or its layout, leaves the rest to a hand, so it
// doesn't count.
//
// What another tool writes, or a generator that declares nothing, has no such check. A comment
// right above its mark, as "# written by buf: the API's stubs", says so, and the receipt notes
// each such mark, for a reviewer to judge: a change can add a mark and its comment at once. It
// notes too the files of a generator that no change is judged by, since it follows the network
// or dagger.toml skips it or its stale check.
//
// It goes by what a generator declares: a file that one's pattern names, and that it never
// writes, passes. Its receipt examines each file of the workspace.
// +check
func (*Reconcile) Marks(ctx context.Context, ws *dagger.Workspace) error {
	source, artifacts := marksFiles.Source(ws), marksFiles.Artifacts(ws)
	workspace := marksFiles.Workspace(ws)

	return keep(ctx, marks.Check.Name, func(run *sarif.Run) error {
		generators, undeclared, err := directory.EachGenerator(ctx, source, artifacts)
		if err != nil {
			return err
		}

		skipped, err := skip.Skipped(ctx, workspace)
		if err != nil {
			return err
		}

		judgment, notes, err := marks.Judge(ctx, treedirectory.Tree{Directory: source}, generators,
			slices.Sorted(maps.Keys(undeclared)), skipped)
		if err != nil {
			return err
		}

		judgment.Record(run)

		for _, note := range notes {
			run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
				WithDescriptor(sarif.NewReportingDescriptorReference().WithID(note.ID)).
				WithMessage(sarif.NewTextMessage(note.Text)))
		}

		return nil
	})
}
